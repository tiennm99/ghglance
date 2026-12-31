package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// defaultHistoryBatch is how many repos' history pages one request carries.
// Ten pages answered in about 3 s when measured, well inside GitHub's 10 s
// limit; a batch that fails is halved, down to one repo per request.
const defaultHistoryBatch = 10

// historyBatchSize returns the client's batch size for history pages.
func (c *Client) historyBatchSize() int {
	if c.serialFetch {
		return 1
	}
	if c.historyBatch > 0 {
		return c.historyBatch
	}
	return defaultHistoryBatch
}

// historyBatchQuery is commitHistoryQuery for k repos at once: alias rN reads
// one page of repo N, named by $oN/$nN, after cursor $cN (null for the first
// page). Every value is a variable, so repo names never enter the query text.
func historyBatchQuery(k int) string {
	var b strings.Builder
	b.WriteString("query($userId: ID!")
	for i := 0; i < k; i++ {
		fmt.Fprintf(&b, ", $o%d: String!, $n%d: String!, $c%d: String", i, i, i)
	}
	b.WriteString(") {")
	for i := 0; i < k; i++ {
		fmt.Fprintf(&b, `
  r%d: repository(owner: $o%d, name: $n%d) {
    defaultBranchRef {
      target {
        ... on Commit {
          history(first: 100, after: $c%d, author: { id: $userId }) {
            pageInfo { hasNextPage endCursor }
            nodes { committedDate authoredDate }
          }
        }
      }
    }
  }`, i, i, i, i)
	}
	b.WriteString("\n}")
	return b.String()
}

// historyWalk is one seed repo's progress through its history.
type historyWalk struct {
	repo   RepoInfo
	owner  string
	cursor *string
	seen   int
	// commits counts the last-year commits read, folded into the language
	// totals once the walk ends, in seed order.
	commits int
	// weeks counts the commits of the last 12 weeks; see countWeek.
	weeks [recentWeeks]int
	// lastCommitted is the committer date of the last commit read.
	lastCommitted time.Time
	done          bool
}

// fetchProductiveBatched reads the same pages as fetchProductiveSerial, but
// carries the next page of up to k repos in one request. Each round reads
// one page of every repo still walking, applies the serial walk's rules to
// it (date filter, commit cap, stop at a page with no last-year commit), and
// drops the repos that rule ends.
//
// Correctness comes before speed in every failure:
//   - A batch that fails as a whole (an HTTP error, a dropped connection, or
//     an error not tied to one repo) is sent again in halves, down to one
//     repo per request, which is the serial query with its retries. A rate
//     limit that one wait did not lift ends the walk instead.
//   - A repo reported NOT_FOUND under its own alias is skipped, as in the
//     serial walk.
//   - Any other error on a repo, or a repo that comes back empty without an
//     explanation, is asked again on its own through the serial query, whose
//     answer is final.
//
// Language totals are folded at the end, repo by repo in seed order, so the
// first colour recorded for each language is the one the serial walk keeps.
func (c *Client) fetchProductiveBatched(ctx context.Context, p *Profile, repos []RepoInfo, loc *time.Location, maxPerRepo int, dateBy CommitDate) error {
	now := c.clock()
	yearAgo := now.AddDate(-1, 0, 0)

	walks := make([]*historyWalk, 0, len(repos))
	for _, r := range repos {
		owner := r.Owner
		if owner == "" {
			owner = p.Login
		}
		walks = append(walks, &historyWalk{repo: r, owner: owner})
	}

	skipped := 0
	defer func() {
		langTotals := map[string]int64{}
		langColor := map[string]string{}
		withLanguage := 0
		for _, w := range walks {
			var repoTotal int64
			for _, l := range w.repo.Languages {
				repoTotal += l.Bytes
			}
			for i := 0; i < w.commits; i++ {
				if attributeCommit(w.repo, repoTotal, langTotals, langColor) {
					withLanguage++
				}
			}
		}
		p.CommitsByLanguage = sortLangStats(langTotals, langColor)
		p.CommitsWithLanguage = withLanguage
		p.RecentRepos = recentRepos(walks, now, maxPerRepo)
		if skipped > 0 {
			c.warn("skipped %d seed repo(s) the API could not find (deleted or renamed)", skipped)
		}
	}()

	// apply folds one page into the walk with the serial walk's rules.
	apply := func(w *historyWalk, h historyPage) {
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
			w.countWeek(now, t)
			w.commits++
			w.seen++
		}
		w.noteLast(h)
		if !h.PageInfo.HasNextPage || !inWindow || reachedCommitCap(w.seen, maxPerRepo) {
			w.done = true
			return
		}
		end := h.PageInfo.EndCursor
		w.cursor = &end
	}

	// single reads a walk's next page through the serial query.
	single := func(w *historyWalk) error {
		vars := map[string]any{"owner": w.owner, "repo": w.repo.Name, "userId": p.ID}
		if w.cursor != nil {
			vars["after"] = *w.cursor
		}
		var resp productiveGQL
		if err := c.query(ctx, commitHistoryQuery, vars, &resp); err != nil {
			if repositoryNotFound(err) {
				skipped++
				w.done = true
				return nil
			}
			return err
		}
		h, ok := resp.Repository.page()
		if !ok {
			w.done = true
			return nil
		}
		apply(w, h)
		return nil
	}

	k := c.historyBatchSize()
	for {
		var active []*historyWalk
		for _, w := range walks {
			if !w.done {
				active = append(active, w)
			}
		}
		if len(active) == 0 {
			return nil
		}
		for i := 0; i < len(active); {
			end := min(i+k, len(active))
			chunk := active[i:end]
			if len(chunk) == 1 {
				if err := single(chunk[0]); err != nil {
					return err
				}
				i = end
				continue
			}
			ok, err := c.historyBatch1(ctx, p.ID, chunk, apply, single, &skipped)
			if err != nil {
				return err
			}
			if !ok {
				// The batch failed as a whole: halve and resend the same repos.
				k = max(1, k/2)
				continue
			}
			i = end
		}
	}
}

// historyBatch1 sends one batched request for chunk and folds each repo's
// page. It reports false, folding nothing, when the request failed as a
// whole and should be split.
func (c *Client) historyBatch1(
	ctx context.Context,
	userID string,
	chunk []*historyWalk,
	apply func(*historyWalk, historyPage),
	single func(*historyWalk) error,
	skipped *int,
) (bool, error) {
	vars := map[string]any{"userId": userID}
	for i, w := range chunk {
		vars[fmt.Sprintf("o%d", i)] = w.owner
		vars[fmt.Sprintf("n%d", i)] = w.repo.Name
		if w.cursor != nil {
			vars[fmt.Sprintf("c%d", i)] = *w.cursor
		} else {
			vars[fmt.Sprintf("c%d", i)] = nil
		}
	}
	data, errs, err := c.queryPartial(ctx, historyBatchQuery(len(chunk)), vars)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if isRateLimitError(err) {
			return false, err
		}
		// Split quietly: the smaller requests either succeed, giving the
		// same pages, or reach one repo per request and report the
		// serial walk's own error.
		return false, nil
	}

	// Sort the errors by alias; one that names no alias spoils the batch.
	byAlias := map[string][]gqlError{}
	for _, e := range errs {
		if len(e.Path) == 0 || !isHistoryAlias(e.Path[0], len(chunk)) {
			return false, nil
		}
		byAlias[e.Path[0]] = append(byAlias[e.Path[0]], e)
	}
	var fields map[string]json.RawMessage
	if len(data) > 0 && string(data) != "null" {
		if err := json.Unmarshal(data, &fields); err != nil {
			return false, nil
		}
	}

	for i, w := range chunk {
		alias := fmt.Sprintf("r%d", i)
		if aliasErrs := byAlias[alias]; len(aliasErrs) > 0 {
			if aliasNotFound(aliasErrs, alias) {
				*skipped++
				w.done = true
				continue
			}
			if err := single(w); err != nil {
				return true, err
			}
			continue
		}
		raw, present := fields[alias]
		if !present || string(raw) == "null" {
			// Empty with no error to say why: let the serial query decide.
			if err := single(w); err != nil {
				return true, err
			}
			continue
		}
		var repo historyRepoGQL
		if err := json.Unmarshal(raw, &repo); err != nil {
			if err := single(w); err != nil {
				return true, err
			}
			continue
		}
		h, ok := repo.page()
		if !ok {
			w.done = true
			continue
		}
		apply(w, h)
	}
	return true, nil
}

// isHistoryAlias reports whether name is one of the k aliases r0..r{k-1}.
func isHistoryAlias(name string, k int) bool {
	for i := 0; i < k; i++ {
		if name == fmt.Sprintf("r%d", i) {
			return true
		}
	}
	return false
}

// aliasNotFound reports whether every error on an alias is NOT_FOUND on the
// alias itself, the batched form of repositoryNotFound.
func aliasNotFound(errs []gqlError, alias string) bool {
	for _, e := range errs {
		if e.Type != "NOT_FOUND" || len(e.Path) != 1 || e.Path[0] != alias {
			return false
		}
	}
	return true
}
