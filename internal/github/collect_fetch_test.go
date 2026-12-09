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
		case orgsQuery:
			return orgsReply(t)
		case "GET /users/tiennm99/orgs?per_page=100":
			return publicOrgsReply(t)
		case outsidePRsQuery:
			return outsideReply(t, 2, 1, 0, nil, false, "")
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
		"commit history failure":   {historyStatus: 500, wantErr: "fetch commit history"},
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
	c, _ := newFixtureClient(t, collectFake(t, true, 500))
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
			return fakeReply{Status: 500, Body: "search down"}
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

// orgVisibilityFake is collectFake with the two org lookups replaced: nil
// member or public lists answer with a failure.
func orgVisibilityFake(t *testing.T, members, public []string) func(fakeCall) fakeReply {
	base := collectFake(t, false, 0)
	return func(call fakeCall) fakeReply {
		switch call.Query {
		case orgsQuery:
			if members == nil {
				return fakeReply{Body: `{"errors":[{"message":"insufficient scopes"}]}`}
			}
			return orgsReply(t, members...)
		case "GET /users/tiennm99/orgs?per_page=100":
			if public == nil {
				return fakeReply{Status: 500, Body: "server error"}
			}
			return publicOrgsReply(t, public...)
		}
		return base(call)
	}
}

func TestCollectHidesOrgsWithPrivateMembership(t *testing.T) {
	c, f := newFixtureClient(t, orgVisibilityFake(t, []string{"Hidden-Org", "public-org"}, []string{"Public-Org"}))
	p, err := Collect(context.Background(), c, "tiennm99", CollectConfig{OwnOwners: OwnOwners{Orgs: true}, Strict: true})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	for owner, want := range map[string]bool{"hidden-org": true, "HIDDEN-ORG": true, "public-org": false, "golang": false, "TienNM99": false, "": false} {
		if got := p.HidesOwner(owner); got != want {
			t.Errorf("HidesOwner(%q) = %v, want %v", owner, got, want)
		}
	}
	if n := len(f.callsFor(orgsQuery)); n != 1 {
		t.Errorf("org lookups = %d, want 1 shared by the mask and the outside-PRs exclusions", n)
	}
	if q := f.callsFor(outsidePRsQuery)[0].str("open"); !strings.Contains(q, "-user:Hidden-Org -user:public-org") {
		t.Errorf("open query = %q, want every member org excluded", q)
	}
}

func TestCollectOrgLookupFailuresMaskMoreAndStayNonFatal(t *testing.T) {
	cases := map[string]struct {
		members, public []string
		hidden, shown   []string
		warn            string
	}{
		"public list fails": {
			members: []string{"hidden-org", "public-org"},
			hidden:  []string{"hidden-org", "public-org"},
			shown:   []string{"golang"},
			warn:    "public org lookup",
		},
		"membership list fails": {
			public: []string{"public-org"},
			hidden: []string{"hidden-org", "golang"},
			shown:  []string{"public-org", "tiennm99"},
			warn:   "org membership lookup",
		},
		"both fail": {
			hidden: []string{"public-org", "golang"},
			shown:  []string{"tiennm99"},
			warn:   "org membership lookup",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c, _ := newFixtureClient(t, orgVisibilityFake(t, tc.members, tc.public))
			var warned []string
			p, err := Collect(context.Background(), c, "tiennm99", CollectConfig{
				Strict: true,
				Warnf:  func(f string, a ...any) { warned = append(warned, fmt.Sprintf(f, a...)) },
			})
			if err != nil {
				t.Fatalf("Collect: %v, want org lookup failures to stay warnings", err)
			}
			if !strings.Contains(strings.Join(warned, "\n"), tc.warn) {
				t.Errorf("warnings = %q, want one mentioning %q", warned, tc.warn)
			}
			for _, o := range tc.hidden {
				if !p.HidesOwner(o) {
					t.Errorf("HidesOwner(%q) = false, want masked", o)
				}
			}
			for _, o := range tc.shown {
				if p.HidesOwner(o) {
					t.Errorf("HidesOwner(%q) = true, want named", o)
				}
			}
		})
	}
}
