package github

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// contributionYearGQL mirrors contributionYearQuery.
type contributionYearGQL struct {
	User *struct {
		ContributionsCollection struct {
			TotalCommitContributions            int `json:"totalCommitContributions"`
			TotalPullRequestReviewContributions int `json:"totalPullRequestReviewContributions"`
			ContributionCalendar                struct {
				Weeks []struct {
					ContributionDays []struct {
						ContributionCount int    `json:"contributionCount"`
						Date              string `json:"date"`
					} `json:"contributionDays"`
				} `json:"weeks"`
			} `json:"contributionCalendar"`
			CommitContributionsByRepository []struct {
				Repository repoNode `json:"repository"`
			} `json:"commitContributionsByRepository"`
		} `json:"contributionsCollection"`
	} `json:"user"`
}

// maxRepositoriesPerWindow mirrors the maxRepositories argument in
// contributionYearQuery. GitHub caps it at 100, and a window that returns
// exactly that many repos is almost certainly truncated.
const maxRepositoriesPerWindow = 100

// contributionWindows splits one calendar year into quarters, dropping any
// quarter that starts after now and clamping the last one to now.
//
// A year-wide window silently loses repos once the user commits in more than
// maxRepositoriesPerWindow of them in that year — the query returns the top
// 100 and says nothing about the rest. Quarters bring most years under the
// ceiling; a quarter that still saturates gets split again by month. The API
// clips contributionCalendar to the exact window (no week-boundary
// spillover), so concatenating quarters yields each day once.
func contributionWindows(year int, now time.Time) [][2]time.Time {
	var out [][2]time.Time
	for q := 0; q < 4; q++ {
		from := time.Date(year, time.Month(q*3+1), 1, 0, 0, 0, 0, time.UTC)
		if from.After(now) {
			break
		}
		to := from.AddDate(0, 3, 0).Add(-time.Second)
		if to.After(now) {
			to = now
		}
		out = append(out, [2]time.Time{from, to})
	}
	return out
}

// FetchContributionsAllTime iterates p.ContributionYears and issues one
// contributionsCollection query per quarter. Each window's payload
// contributes:
//
//   - Days → p.DailyContributionsAllTime
//   - Commit count → p.TotalCommitsAllTime
//   - Review count → p.TotalReviewsAllTime
//   - Repos the user committed in → p.SeedRepos (deduplicated by owner/name,
//     most recently active first, and, once every window has come back, only
//     those whose latest window ends within the last year: commit probing
//     covers only that year, so older repos cannot add a commit and would
//     cost a request each)
//
// Fork and private repos are filtered client-side per opts so the caller can
// run the same pipeline with different visibility policies. A window that
// comes back without user data is skipped so the rest still fill in; the
// skipped windows are reported together as one error once the loop ends.
func (c *Client) FetchContributionsAllTime(ctx context.Context, p *Profile, opts FetchOptions) error {
	return c.fetchContributionsAllTime(ctx, p, opts, false)
}

// fetchContributionsAllTime is FetchContributionsAllTime with one shortcut:
// with calendarOnlyOld, the years that end before the last-year cutoff are
// read calendar-only, several to a request (see fetchOldYearCalendars).
// Their repo lists could only add seeds that the cutoff then drops, so the
// kept seeds and every card stay the same. Collect always takes it; the
// exported FetchContributionsAllTime keeps the one-request-per-window path as
// the reference the differential tests compare against.
func (c *Client) fetchContributionsAllTime(ctx context.Context, p *Profile, opts FetchOptions, calendarOnlyOld bool) error {
	years := append([]int(nil), p.ContributionYears...)
	sort.Ints(years) // ascending so the concatenated series is oldest→newest

	lastActive := map[string]time.Time{} // "owner/name" → end of latest window it appeared in
	now := c.clock().UTC()
	var missing []string
	complete := false

	// Rank on every exit path, so a cap applied to a partial list still
	// keeps the most recently active repos. Trim only when every window
	// came back: after an error or a skipped window, a repo's latest
	// activity may sit in a window never read, and dropping it would hide
	// its last-year commits from the commit probe.
	defer func() {
		rankByRecentActivity(p.SeedRepos, lastActive)
		if complete {
			p.SeedRepos = dropInactiveSince(p.SeedRepos, lastActive, now.AddDate(-1, 0, 0))
		}
	}()

	fetch := func(from, to time.Time, foldCalendar bool) (bool, error) {
		saturated, err := c.fetchContributionWindow(ctx, p, opts, from, to, lastActive, foldCalendar)
		if errors.Is(err, errNoUserData) {
			missing = append(missing, from.Format("2006-01-02")+".."+to.Format("2006-01-02"))
			return false, nil
		}
		return saturated, err
	}

	// quarters folds one year through the quarter windows, re-asking a
	// saturated quarter by month.
	quarters := func(y int) error {
		for _, w := range contributionWindows(y, now) {
			saturated, err := fetch(w[0], w[1], true)
			if err != nil {
				return err
			}
			if !saturated {
				continue
			}
			// The quarter came back at the ceiling, so its repo list is
			// truncated. Re-ask month by month to recover the tail. Only the
			// repo lists are merged — the quarter already contributed its
			// days, commit and review totals, and folding them again would
			// double-count.
			for _, m := range monthWindows(w[0], w[1]) {
				if _, err := fetch(m[0], m[1], false); err != nil {
					return err
				}
			}
		}
		return nil
	}

	cutoff := now.AddDate(-1, 0, 0)
	var old []int
	if calendarOnlyOld && oldYearsCalendarOnly && !c.serialFetch {
		for _, y := range years {
			if !yearEnd(y).Before(cutoff) {
				break
			}
			old = append(old, y)
		}
	}
	// Old years first and in order, so the days append oldest first, as
	// the quarter loop appends them.
	cache := newYearCalendarCache(p.Login, old)
	for _, y := range old {
		yc, ok, err := cache.get(ctx, c, y)
		if err != nil {
			return err
		}
		if !ok {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := quarters(y); err != nil {
				return err
			}
			continue
		}
		p.TotalCommitsAllTime += yc.total
		p.TotalReviewsAllTime += yc.reviews
		p.DailyContributionsAllTime = append(p.DailyContributionsAllTime, yc.days...)
	}
	for _, y := range years[len(old):] {
		if err := quarters(y); err != nil {
			return err
		}
	}
	complete = len(missing) == 0
	if !complete {
		return fmt.Errorf("%w for %s; all-time totals are partial", errNoUserData, strings.Join(missing, ", "))
	}
	return nil
}

// errNoUserData marks a contribution window whose response held no user.
var errNoUserData = errors.New("contributions returned no user data")

// rankByRecentActivity orders repos by the end of the latest window each
// was seen in, newest first. Ties keep their first-seen order.
func rankByRecentActivity(repos []RepoInfo, lastActive map[string]time.Time) {
	sort.SliceStable(repos, func(i, j int) bool {
		return lastActive[repos[i].Owner+"/"+repos[i].Name].After(lastActive[repos[j].Owner+"/"+repos[j].Name])
	})
}

// dropInactiveSince keeps the repos whose latest window ends at or after
// cutoff. repos must already be ranked by rankByRecentActivity, so the kept
// ones are a prefix.
func dropInactiveSince(repos []RepoInfo, lastActive map[string]time.Time, cutoff time.Time) []RepoInfo {
	for i, r := range repos {
		if lastActive[r.Owner+"/"+r.Name].Before(cutoff) {
			return repos[:i]
		}
	}
	return repos
}

// monthWindows splits an arbitrary window into calendar months, clamped to the
// window's own bounds so the pieces cover exactly the same span.
func monthWindows(from, to time.Time) [][2]time.Time {
	var out [][2]time.Time
	start := from
	for start.Before(to) || start.Equal(to) {
		next := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
		end := next.Add(-time.Second)
		if end.After(to) {
			end = to
		}
		out = append(out, [2]time.Time{start, end})
		start = next
	}
	return out
}

// fetchContributionWindow folds a single contributionsCollection window into
// the profile and reports whether its repo list came back at the ceiling (and
// so is truncated). foldCalendar is false for the month re-queries that follow
// a saturated quarter: those exist only to recover repos, and re-folding their
// days would count the same contributions twice. lastActive records, per
// "owner/name", the end of the latest window the repo appeared in.
func (c *Client) fetchContributionWindow(
	ctx context.Context,
	p *Profile,
	opts FetchOptions,
	from, to time.Time,
	lastActive map[string]time.Time,
	foldCalendar bool,
) (bool, error) {
	vars := map[string]any{
		"login": p.Login,
		"from":  from.Format(time.RFC3339),
		"to":    to.Format(time.RFC3339),
	}
	var resp contributionYearGQL
	if err := c.query(ctx, contributionYearQuery, vars, &resp); err != nil {
		return false, err
	}
	if resp.User == nil {
		return false, errNoUserData
	}

	cc := resp.User.ContributionsCollection
	if foldCalendar {
		p.TotalCommitsAllTime += cc.TotalCommitContributions
		p.TotalReviewsAllTime += cc.TotalPullRequestReviewContributions
		for _, w := range cc.ContributionCalendar.Weeks {
			for _, d := range w.ContributionDays {
				t, err := time.Parse("2006-01-02", d.Date)
				if err != nil {
					continue
				}
				p.DailyContributionsAllTime = append(p.DailyContributionsAllTime, DailyContribution{
					Date:  t,
					Count: d.ContributionCount,
				})
			}
		}
	}

	saturated := len(cc.CommitContributionsByRepository) >= maxRepositoriesPerWindow
	if saturated && !foldCalendar {
		// A month at the ceiling has nowhere finer to go, so this is as
		// complete as the API will answer. Say so instead of implying the
		// list covers everything. It stays a warning even under Strict:
		// heavy contributors would otherwise fail on every run.
		c.warn("contributions %s..%s hit the %d-repo ceiling even at month granularity; some repos are missing from commit probing",
			from.Format("2006-01-02"), to.Format("2006-01-02"), maxRepositoriesPerWindow)
	}

	for _, cr := range cc.CommitContributionsByRepository {
		r := cr.Repository
		if r.IsFork && !opts.IncludeForks {
			continue
		}
		if r.IsPrivate && !opts.IncludePrivate {
			continue
		}
		info := r.toRepoInfo(p.Login)
		key := info.Owner + "/" + info.Name
		last, ok := lastActive[key]
		if to.After(last) {
			lastActive[key] = to
		}
		if ok {
			continue
		}
		p.SeedRepos = append(p.SeedRepos, info)
	}
	return saturated, nil
}
