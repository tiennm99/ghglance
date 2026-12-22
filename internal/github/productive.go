package github

import (
	"context"
	"time"
)

// productiveGQL is the response shape for commitHistoryQuery.
type productiveGQL struct {
	Repository *historyRepoGQL `json:"repository"`
}

// historyRepoGQL is one repository's history page, in commitHistoryQuery
// and under each alias of a batched history query.
type historyRepoGQL struct {
	DefaultBranchRef *struct {
		Target *struct {
			History historyPage `json:"history"`
		} `json:"target"`
	} `json:"defaultBranchRef"`
}

// historyPage is one page of a repository's commit history.
type historyPage struct {
	PageInfo struct {
		HasNextPage bool   `json:"hasNextPage"`
		EndCursor   string `json:"endCursor"`
	} `json:"pageInfo"`
	Nodes []struct {
		CommittedDate string `json:"committedDate"`
		AuthoredDate  string `json:"authoredDate"`
	} `json:"nodes"`
}

// page returns the history page, or false when the repository has no
// default branch or no commit at its tip.
func (r *historyRepoGQL) page() (historyPage, bool) {
	if r == nil || r.DefaultBranchRef == nil || r.DefaultBranchRef.Target == nil {
		return historyPage{}, false
	}
	return r.DefaultBranchRef.Target.History, true
}

// scaleFactor is the fixed-point multiplier used when distributing a single
// commit across several languages by byte share. Stored in LangStat.Value
// (int64) so the existing sort + percentage math keeps working; the absolute
// magnitude is irrelevant because the card renders percentages.
const scaleFactor = 10_000

// reachedCommitCap reports whether a repo has given up enough commits to stop
// paginating. A cap of zero or less means no cap — keep going until the
// history runs out — matching how -top-repos treats zero. Without the guard a
// zero cap would stop before the first page and quietly empty every
// commit-derived card.
func reachedCommitCap(seen, maxPerRepo int) bool {
	if maxPerRepo <= 0 {
		return false
	}
	return seen >= maxPerRepo
}

// CommitDate picks which of a commit's two timestamps dates it on the
// commit-based cards.
type CommitDate int

const (
	// CommitterDate is when the commit was last written to history; a
	// rebase, amend or cherry-pick moves it. The default.
	CommitterDate CommitDate = iota
	// AuthorDate is when the change was first written, which a rebase keeps,
	// so the punch card shows the hours the work was done.
	AuthorDate
)

// FetchProductive paginates the default-branch commit history (authored by
// the target user) for each repo, counting commits from the last year up to
// maxPerRepo of them (0 = all), and fills the last-year commit aggregates on
// the Profile: p.PunchCard, p.CommitsByLanguage, p.CommitsWithLanguage and
// p.RecentRepos.
//
// Paging a repo stops at the first page that holds no last-year commit, so
// a long history costs one page past the year boundary instead of a walk to
// its first commit; out-of-order dates within a page still count. loc is
// applied to the chosen date so the punch card reflects the user's timezone;
// dateBy picks that date and also decides which commits fall in the last
// year.
//
// A repo the API reports as not found (deleted or renamed since it was
// listed) is skipped and the walk goes on; the skips are reported as one
// count, without names, since run logs may be public while the repos are not.
//
// Pages of several repos travel in one request (see fetchProductiveBatched);
// the cards come out the same as when every page is its own request
// (fetchProductiveSerial), which is what a batch size of 1 runs.
func (c *Client) FetchProductive(ctx context.Context, p *Profile, repos []RepoInfo, loc *time.Location, maxPerRepo int, dateBy CommitDate) error {
	if loc == nil {
		loc = time.UTC
	}
	if c.historyBatchSize() > 1 {
		return c.fetchProductiveBatched(ctx, p, repos, loc, maxPerRepo, dateBy)
	}
	return c.fetchProductiveSerial(ctx, p, repos, loc, maxPerRepo, dateBy)
}

// fetchProductiveSerial walks one repo after another, one page per request.
// It is the reference the batched walk must match.
func (c *Client) fetchProductiveSerial(ctx context.Context, p *Profile, repos []RepoInfo, loc *time.Location, maxPerRepo int, dateBy CommitDate) error {
	now := c.clock()
	yearAgo := now.AddDate(-1, 0, 0)

	langTotals := map[string]int64{}
	langColor := map[string]string{}

	withLanguage := 0
	walks := make([]*historyWalk, 0, len(repos))

	// Build the language and per-repo aggregates on every exit path, so an
	// error part-way through leaves them as partially filled as the punch
	// card.
	skipped := 0
	defer func() {
		p.CommitsByLanguage = sortLangStats(langTotals, langColor)
		p.CommitsWithLanguage = withLanguage
		p.RecentRepos = recentRepos(walks, now, maxPerRepo)
		if skipped > 0 {
			c.warn("skipped %d seed repo(s) the API could not find (deleted or renamed)", skipped)
		}
	}()

repoLoop:
	for _, repo := range repos {
		// Precompute the repo's total language bytes once; attributeCommit
		// reuses it for every commit instead of re-summing ~10 edges per
		// call in the inner loop.
		var repoTotal int64
		for _, l := range repo.Languages {
			repoTotal += l.Bytes
		}

		var cursor *string
		w := &historyWalk{repo: repo}
		walks = append(walks, w)
		for !reachedCommitCap(w.seen, maxPerRepo) {
			owner := repo.Owner
			if owner == "" {
				owner = p.Login
			}
			vars := map[string]any{
				"owner":  owner,
				"repo":   repo.Name,
				"userId": p.ID,
			}
			if cursor != nil {
				vars["after"] = *cursor
			}

			var resp productiveGQL
			if err := c.query(ctx, commitHistoryQuery, vars, &resp); err != nil {
				if repositoryNotFound(err) {
					skipped++
					continue repoLoop
				}
				return err
			}
			h, ok := resp.Repository.page()
			if !ok {
				break
			}
			inWindow := false
			for _, n := range h.Nodes {
				date := n.CommittedDate
				if dateBy == AuthorDate {
					date = n.AuthoredDate
				}
				t, err := time.Parse(time.RFC3339, date)
				if err != nil {
					continue
				}
				if t.Before(yearAgo) {
					continue
				}
				inWindow = true
				tl := t.In(loc)
				p.PunchCard[tl.Weekday()][tl.Hour()]++
				if attributeCommit(repo, repoTotal, langTotals, langColor) {
					withLanguage++
				}
				w.countWeek(now, t)
				w.seen++
			}
			w.noteLast(h)
			if !h.PageInfo.HasNextPage || !inWindow {
				break
			}
			end := h.PageInfo.EndCursor
			cursor = &end
		}
	}
	return nil
}

// attributeCommit distributes a single commit across the repo's languages
// proportional to byte share. Callers pass in the precomputed per-repo byte
// total so this hot-path loop doesn't re-sum language edges every commit.
// Falls back to the primary language when no byte breakdown is available
// (empty repo or linguist-free repo), and reports whether any language was
// credited.
func attributeCommit(repo RepoInfo, repoTotal int64, commitsByLang map[string]int64, langColor map[string]string) bool {
	if repoTotal == 0 {
		if repo.PrimaryLanguage == "" {
			return false
		}
		commitsByLang[repo.PrimaryLanguage] += scaleFactor
		if _, ok := langColor[repo.PrimaryLanguage]; !ok {
			langColor[repo.PrimaryLanguage] = repo.PrimaryColor
		}
		return true
	}
	credited := false
	for _, l := range repo.Languages {
		share := int64(scaleFactor) * l.Bytes / repoTotal
		if share == 0 {
			continue
		}
		credited = true
		commitsByLang[l.Name] += share
		if _, ok := langColor[l.Name]; !ok {
			langColor[l.Name] = l.Color
		}
	}
	return credited
}
