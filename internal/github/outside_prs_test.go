package github

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// outsideReply answers outsidePRsQuery with the three counts and one page of
// merged PRs in the given repos. Repo i of the page has 10*(i+1) stars, and
// every repo but "b/y" has a primary language coloured "#" plus its name.
func outsideReply(t *testing.T, merged, closed, open int, repos []string, next bool, cursor string) fakeReply {
	t.Helper()
	nodes := make([]any, len(repos))
	for i, r := range repos {
		repo := map[string]any{"nameWithOwner": r, "stargazerCount": 10 * (i + 1), "primaryLanguage": nil}
		if r != "b/y" {
			repo["primaryLanguage"] = map[string]any{"name": "Go", "color": "#" + r}
		}
		nodes[i] = map[string]any{"repository": repo}
	}
	return dataReply(t, map[string]any{
		"closed": map[string]any{"issueCount": closed},
		"open":   map[string]any{"issueCount": open},
		"merged": map[string]any{
			"issueCount": merged,
			"pageInfo":   map[string]any{"hasNextPage": next, "endCursor": cursor},
			"nodes":      nodes,
		},
	})
}

func TestParseOwnOwners(t *testing.T) {
	cases := []struct {
		in      string
		want    OwnOwners
		wantErr bool
	}{
		{"", OwnOwners{}, false},
		{"@orgs", OwnOwners{Orgs: true}, false},
		{" @ORGS , alt-account,other ", OwnOwners{Orgs: true, Extra: []string{"alt-account", "other"}}, false},
		{"foo", OwnOwners{Extra: []string{"foo"}}, false},
		{"foo bar", OwnOwners{}, true},
		{"-user:evil", OwnOwners{}, true},
	}
	for _, c := range cases {
		got, err := ParseOwnOwners(c.in)
		if (err != nil) != c.wantErr {
			t.Errorf("ParseOwnOwners(%q) err = %v, wantErr %v", c.in, err, c.wantErr)
			continue
		}
		if got.Orgs != c.want.Orgs || strings.Join(got.Extra, ",") != strings.Join(c.want.Extra, ",") {
			t.Errorf("ParseOwnOwners(%q) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

func TestOutsideSearchQueries(t *testing.T) {
	since := time.Date(2025, 12, 2, 10, 0, 0, 0, time.UTC)
	q := outsideSearchQueries("me", []string{"me", "my-org"}, since)
	base := "type:pr is:public author:me -user:me -user:my-org"
	want := map[string]string{
		"merged": base + " is:merged merged:>=2025-12-02 sort:created-desc",
		"closed": base + " is:closed is:unmerged closed:>=2025-12-02",
		"open":   base + " is:open",
	}
	for k, v := range want {
		if q[k] != v {
			t.Errorf("%s = %q, want %q", k, q[k], v)
		}
	}
	// GraphQL rejects a variable the query does not declare, so the map must
	// hold exactly the searches outsidePRsQuery runs.
	if len(q) != len(want) {
		t.Errorf("got %d search strings, want %d: %v", len(q), len(want), q)
	}
}

func TestFetchOutsidePRsExcludesOrgsAndPagesMerged(t *testing.T) {
	c, f := newFakeClient(t, func(call fakeCall) fakeReply {
		switch call.Query {
		case orgsQuery:
			return dataReply(t, map[string]any{"user": map[string]any{
				"organizations": map[string]any{"nodes": []any{
					map[string]any{"login": "my-org"},
					map[string]any{"login": "Me"}, // duplicate of the login, dropped
				}},
			}})
		case outsidePRsQuery:
			if call.str("after") == "" {
				return outsideReply(t, 3, 1, 4, []string{"a/x", "b/y"}, true, "c1")
			}
			return outsideReply(t, 3, 1, 4, []string{"a/x"}, false, "")
		}
		t.Errorf("unexpected query %.40q", call.Query)
		return fakeReply{Status: 500}
	})
	p := &Profile{Login: "me"}
	if err := c.FetchOutsidePRs(context.Background(), p, OwnOwners{Orgs: true, Extra: []string{"alt"}}, time.Now()); err != nil {
		t.Fatalf("FetchOutsidePRs: %v", err)
	}
	calls := f.callsFor(outsidePRsQuery)
	if len(calls) != 2 {
		t.Fatalf("search calls = %d, want 2 pages", len(calls))
	}
	if calls[0].Vars["counts"] != true || calls[1].Vars["counts"] != false {
		t.Errorf("counts = %v then %v, want the count searches on the first page only", calls[0].Vars["counts"], calls[1].Vars["counts"])
	}
	if q := calls[0].str("merged"); !strings.Contains(q, "-user:me -user:my-org -user:alt is:merged") {
		t.Errorf("merged query = %q, want login, org and extra excluded once each", q)
	}
	o := p.Outside
	if o == nil || o.Merged != 3 || o.Closed != 1 || o.Open != 4 {
		t.Fatalf("outside = %+v, want 3/1/4", o)
	}
	if o.MergedRepoCount != 2 || o.TopRepos[0].NameWithOwner != "a/x" || o.TopRepos[0].Merged != 2 {
		t.Errorf("top repos = %+v, want a/x with 2 first", o.TopRepos)
	}
	want := []OutsideRepo{
		{NameWithOwner: "a/x", Merged: 2, Stars: 10, PrimaryColor: "#a/x"},
		{NameWithOwner: "b/y", Merged: 1, Stars: 20}, // no primary language
	}
	if !reflect.DeepEqual(o.TopRepos, want) {
		t.Errorf("top repos = %+v, want %+v", o.TopRepos, want)
	}
}

func TestFetchOutsidePRsFallsBackWhenOrgLookupFails(t *testing.T) {
	var warned []string
	c, f := newFakeClient(t, func(call fakeCall) fakeReply {
		switch call.Query {
		case orgsQuery:
			return fakeReply{Body: `{"errors":[{"message":"insufficient scopes"}]}`}
		case outsidePRsQuery:
			return outsideReply(t, 1, 0, 0, []string{"a/x"}, false, "")
		}
		return fakeReply{Status: 500}
	})
	c.warnf = func(format string, args ...any) { warned = append(warned, format) }
	p := &Profile{Login: "me"}
	if err := c.FetchOutsidePRs(context.Background(), p, OwnOwners{Orgs: true}, time.Now()); err != nil {
		t.Fatalf("FetchOutsidePRs: %v", err)
	}
	if len(warned) == 0 {
		t.Error("org lookup failure was not reported")
	}
	if q := f.callsFor(outsidePRsQuery)[0].str("open"); !strings.HasSuffix(q, "author:me -user:me is:open") {
		t.Errorf("open query = %q, want only the login excluded", q)
	}
	if p.Outside == nil || p.Outside.Merged != 1 {
		t.Errorf("outside = %+v, want the card filled anyway", p.Outside)
	}
}

// TestFetchOutsidePRsWarnsPastSearchLimit: GitHub's search stops at 1,000
// results and reports no next page there, so only the count shows the gap.
func TestFetchOutsidePRsWarnsPastSearchLimit(t *testing.T) {
	for _, tc := range []struct{ merged, warnings int }{{1000, 0}, {1500, 1}} {
		page := 0
		c, f := newFakeClient(t, func(fakeCall) fakeReply {
			page++
			return outsideReply(t, tc.merged, 0, 0, []string{"a/x"}, page < maxOutsidePages, "c"+strconv.Itoa(page))
		})
		var warnings []string
		c.warnf = func(format string, args ...any) { warnings = append(warnings, fmt.Sprintf(format, args...)) }
		if err := c.FetchOutsidePRs(context.Background(), &Profile{Login: "me"}, OwnOwners{}, time.Now()); err != nil {
			t.Fatalf("FetchOutsidePRs: %v", err)
		}
		if n := len(f.callsFor(outsidePRsQuery)); n != maxOutsidePages {
			t.Errorf("%d merged: %d searches, want %d", tc.merged, n, maxOutsidePages)
		}
		if len(warnings) != tc.warnings {
			t.Errorf("%d merged: warnings = %q, want %d", tc.merged, warnings, tc.warnings)
		}
	}
}
