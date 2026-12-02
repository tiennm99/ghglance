package github

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// fixtureNow is the clock the fixed-year fixtures run at: late 2024, so
// every 2024 window ends inside the last-year window.
var fixtureNow = time.Date(2024, 12, 20, 0, 0, 0, 0, time.UTC)

// newFixtureClient is newFakeClient with the clock pinned to fixtureNow.
func newFixtureClient(t *testing.T, handle func(fakeCall) fakeReply) (*Client, *fakeGitHub) {
	t.Helper()
	c, f := newFakeClient(t, handle)
	c.now = func() time.Time { return fixtureNow }
	return c, f
}

// collectFake answers the queries Collect runs: a profile active in
// 2024, an "old" repo committed to in Q1 and a "new" one in Q4. aprilNoUser
// makes the Q2 window come back without a user; historyStatus, when non-zero,
// fails every commit-history request with that HTTP status.
func collectFake(t *testing.T, aprilNoUser bool, historyStatus int) func(fakeCall) fakeReply {
	return func(call fakeCall) fakeReply {
		switch call.Query {
		case profileQuery:
			u := profileUser("tiennm99", "Tien", 1, nil, false, "")
			u["contributionsCollection"].(map[string]any)["contributionYears"] = []int{2024}
			return dataReply(t, map[string]any{"user": u})
		case contributionYearQuery:
			from, _ := windowOf(t, call)
			switch from.Month() {
			case time.January:
				return contributionWindowReply(t, 1, nil, []any{repoJSON("tiennm99", "old", "Go", 10)})
			case time.April:
				if aprilNoUser {
					return dataReply(t, map[string]any{"user": nil})
				}
			case time.October:
				return contributionWindowReply(t, 1, nil, []any{repoJSON("tiennm99", "new", "Go", 10)})
			}
			return contributionWindowReply(t, 0, nil, nil)
		case outsidePRsQuery:
			return outsideReply(t, 3, 2, 1, 0, nil, false, "")
		case topCommitReposQuery:
			return dataReply(t, map[string]any{"user": map[string]any{"contributionsCollection": map[string]any{
				"commitContributionsByRepository": []any{
					map[string]any{"contributions": map[string]any{"totalCount": 4}, "repository": repoJSON("tiennm99", "new", "Go", 10)},
				},
			}}})
		case commitHistoryQuery:
			if historyStatus != 0 {
				return fakeReply{Status: historyStatus, Body: "upstream failure"}
			}
			return historyReply(t, []time.Time{fixtureNow.AddDate(0, 0, -1)}, false, "")
		}
		t.Errorf("unexpected query %.40q", call.Query)
		return fakeReply{Status: 500}
	}
}

func TestCollectTopReposKeepsMostRecentlyActive(t *testing.T) {
	c, f := newFixtureClient(t, collectFake(t, false, 0))
	p, err := Collect(context.Background(), c, "tiennm99", CollectConfig{TopRepos: 1})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	calls := f.callsFor(commitHistoryQuery)
	if len(calls) != 1 || calls[0].str("repo") != "new" {
		t.Errorf("probed repos = %v, want only the recently active \"new\"", calls)
	}
	if len(p.SeedRepos) != 2 {
		t.Errorf("seeds = %d, want both repos listed before the cap", len(p.SeedRepos))
	}
}

func TestCollectStrictTurnsStageFailuresIntoErrors(t *testing.T) {
	cases := map[string]struct {
		aprilNoUser   bool
		historyStatus int
		wantErr       string
	}{
		"window without user data": {aprilNoUser: true, wantErr: "fetch all-time contributions"},
		"commit history failure":   {historyStatus: 502, wantErr: "fetch commit history"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c, _ := newFixtureClient(t, collectFake(t, tc.aprilNoUser, tc.historyStatus))
			var warnings []string
			_, err := Collect(context.Background(), c, "tiennm99", CollectConfig{
				Strict: true,
				Warnf:  func(f string, a ...any) { warnings = append(warnings, fmt.Sprintf(f, a...)) },
			})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, tc.wantErr)
			}
			if len(warnings) != 0 {
				t.Errorf("strict run also warned: %q", warnings)
			}
		})
	}
}

func TestCollectWarnsAndReturnsPartialProfileWhenNotStrict(t *testing.T) {
	c, _ := newFixtureClient(t, collectFake(t, true, 502))
	var warnings []string
	p, err := Collect(context.Background(), c, "tiennm99", CollectConfig{
		Warnf: func(f string, a ...any) { warnings = append(warnings, fmt.Sprintf(f, a...)) },
	})
	if err != nil || p == nil {
		t.Fatalf("Collect = %v, %v; want a partial profile and no error", p, err)
	}
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "no user data") || !strings.Contains(joined, "commit history") {
		t.Errorf("warnings = %q, want both stage failures reported", warnings)
	}
	if c.warnf != nil {
		t.Error("Collect replaced the caller's client warn sink")
	}
}

func TestCollectKeepsOutsidePRFailureNonFatalUnderStrict(t *testing.T) {
	base := collectFake(t, false, 0)
	c, _ := newFixtureClient(t, func(call fakeCall) fakeReply {
		if call.Query == outsidePRsQuery {
			return fakeReply{Status: 502, Body: "search down"}
		}
		return base(call)
	})
	var warned []string
	p, err := Collect(context.Background(), c, "tiennm99", CollectConfig{
		Strict: true,
		Warnf:  func(f string, a ...any) { warned = append(warned, fmt.Sprintf(f, a...)) },
	})
	if err != nil {
		t.Fatalf("Collect: %v, want the outside-PRs failure to stay a warning", err)
	}
	if p.Outside != nil || len(warned) != 1 || !strings.Contains(warned[0], "outside-PRs") {
		t.Errorf("outside = %+v, warned = %q", p.Outside, warned)
	}
	if len(p.TopCommitRepos) != 1 || p.TopCommitRepos[0].Commits != 4 {
		t.Errorf("top commit repos = %+v", p.TopCommitRepos)
	}
}
