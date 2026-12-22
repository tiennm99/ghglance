package github

import (
	"strings"
	"testing"
	"time"
)

// commitsAgo returns one commit per age, dated that long before storeNow.
func commitsAgo(ages ...time.Duration) []storeCommit {
	var out []storeCommit
	for _, a := range ages {
		d := storeNow.Add(-a)
		out = append(out, storeCommit{committed: d, authored: d})
	}
	return out
}

// TestRecentReposWeeklyBins covers the bin edges, the order, the cap mark and
// the language base on both history walks.
func TestRecentReposWeeklyBins(t *testing.T) {
	const day = 24 * time.Hour
	repos := []*storeRepo{
		{owner: "o", name: "edges", commits: commitsAgo(
			-8*day,               // too far in the future for any bin
			0, 7*day-time.Second, // newest bin
			7*day,              // one bin back
			84*day-time.Second, // oldest bin
			84*day, 200*day,    // too old
		)},
		{owner: "o", name: "stale", commits: commitsAgo(100 * day)},
		{owner: "o", name: "b-tie", commits: commitsAgo(day, 2*day)},
		{owner: "o", name: "a-tie", commits: commitsAgo(day, 2*day)},
		{owner: "o", name: "busy", commits: commitsAgo(day, day, day, day, day, day, day)},
	}
	for _, batch := range []int{1, 10} {
		got := runWalk(t, repos, batch, 7, CommitterDate)
		if got.err != "" {
			t.Fatalf("batch %d: %s", batch, got.err)
		}
		var names []string
		for _, r := range got.recent {
			names = append(names, r.Repo.Name)
		}
		if s := strings.Join(names, ","); s != "busy,edges,a-tie,b-tie" {
			t.Fatalf("batch %d: recent repos = %s, want busy, edges, a-tie, b-tie and no stale", batch, s)
		}
		busy, edges, tie := got.recent[0], got.recent[1], got.recent[2]
		if want := [12]int{0: 1, 10: 1, 11: 2}; edges.Weeks != want || edges.Total != 4 {
			t.Errorf("batch %d: edges = %v, total %d; want %v, total 4", batch, edges.Weeks, edges.Total, want)
		}
		// edges reached the cap too, but it has commits older than the bins,
		// so nothing inside them was missed.
		if !busy.Capped || edges.Capped || tie.Capped {
			t.Errorf("batch %d: capped = %v/%v/%v for busy/edges/tie, want only busy", batch, busy.Capped, edges.Capped, tie.Capped)
		}
		// b-tie is the seed without any language: its two commits are left out.
		if want := 7 + 1 + 2 + 7; got.withLang != want {
			t.Errorf("batch %d: commits with a language = %d, want %d", batch, got.withLang, want)
		}
	}
	for _, r := range runWalk(t, repos, 10, 0, CommitterDate).recent {
		if r.Capped {
			t.Errorf("%s is capped on a walk without a cap", r.Repo.Name)
		}
	}
}

// TestRecentReposCappedByCommitterDate dates commits by author, as a run
// does. A rebased old commit among the newest must not hide the cap, and a
// walk whose committer dates left the bins missed nothing in them.
func TestRecentReposCappedByCommitterDate(t *testing.T) {
	const day = 24 * time.Hour
	commit := func(committed, authored time.Duration) storeCommit {
		return storeCommit{committed: storeNow.Add(-committed), authored: storeNow.Add(-authored)}
	}
	repos := []*storeRepo{
		{owner: "o", name: "rebased", commits: []storeCommit{
			commit(day, day), commit(2*day, 200*day), commit(3*day, 3*day), commit(4*day, 150*day)}},
		{owner: "o", name: "left", commits: []storeCommit{
			commit(day, day), commit(2*day, 2*day), commit(3*day, 3*day), commit(84*day, 84*day)}},
	}
	for _, batch := range []int{1, 10} {
		got := runWalk(t, repos, batch, 4, AuthorDate)
		if got.err != "" || len(got.recent) != 2 {
			t.Fatalf("batch %d: %d repos, error %q", batch, len(got.recent), got.err)
		}
		for _, r := range got.recent {
			wantTotal, wantCapped := 2, true
			if r.Repo.Name == "left" {
				wantTotal, wantCapped = 3, false
			}
			if r.Total != wantTotal || r.Capped != wantCapped {
				t.Errorf("batch %d: %s = %d, capped %v; want %d, %v", batch, r.Repo.Name, r.Total, r.Capped, wantTotal, wantCapped)
			}
		}
	}
}

// TestQueriesAskForTheTotalsTheyFill guards the query text: the fake API
// answers fields a query never asked for, so a missing one would pass every
// other test and read as zero on a real account.
func TestQueriesAskForTheTotalsTheyFill(t *testing.T) {
	for _, tc := range []struct {
		name, query string
		fields      []string
	}{
		{"profile", profileQuery, []string{"totalPullRequestContributions", "totalIssueContributions", "totalPullRequestReviewContributions"}},
		{"contribution window", contributionYearQuery, []string{"totalCommitContributions", "totalPullRequestReviewContributions"}},
		{"old years", oldYearCalendarQuery(1), []string{"totalCommitContributions", "totalPullRequestReviewContributions"}},
		{"outside PRs", outsidePRsQuery, []string{"stargazerCount", "primaryLanguage { name color }"}},
	} {
		for _, f := range tc.fields {
			if !strings.Contains(tc.query, f) {
				t.Errorf("%s query does not ask for %s", tc.name, f)
			}
		}
	}
}
