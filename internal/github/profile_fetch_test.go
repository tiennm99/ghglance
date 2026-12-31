package github

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// profileUser builds the user object of a profileQuery response.
func profileUser(login, name string, followers int, repos []any, hasNext bool, cursor string) map[string]any {
	return map[string]any{
		"id":           "U_1",
		"login":        login,
		"name":         name,
		"createdAt":    "2015-06-01T00:00:00Z",
		"followers":    map[string]any{"totalCount": followers},
		"pullRequests": map[string]any{"totalCount": 7},
		"issues":       map[string]any{"totalCount": 3},
		"contributionsCollection": map[string]any{
			"contributionYears":                   []int{2026, 2025},
			"totalCommitContributions":            30,
			"totalPullRequestContributions":       5,
			"totalIssueContributions":             2,
			"totalPullRequestReviewContributions": 6,
			"contributionCalendar": map[string]any{
				"weeks": []any{map[string]any{"contributionDays": []any{
					map[string]any{"contributionCount": 1, "date": "2026-01-01"},
					map[string]any{"contributionCount": 2, "date": "2026-01-02"},
				}}},
			},
		},
		"repositories": map[string]any{
			"totalCount": 99,
			"pageInfo":   map[string]any{"hasNextPage": hasNext, "endCursor": cursor},
			"nodes":      repos,
		},
	}
}

func withRepoFields(r map[string]any, kv ...any) map[string]any {
	for i := 0; i+1 < len(kv); i += 2 {
		r[kv[i].(string)] = kv[i+1]
	}
	return r
}

func TestFetchProfileAggregatesFilteredReposAcrossPages(t *testing.T) {
	page0 := []any{
		withRepoFields(repoJSON("tiennm99", "own", "Go", 100), "stargazerCount", 5),
		withRepoFields(repoJSON("tiennm99", "fork", "Go", 100), "isFork", true, "stargazerCount", 100),
		withRepoFields(repoJSON("tiennm99", "secret", "Go", 100), "isPrivate", true, "stargazerCount", 7),
		withRepoFields(repoJSON("some-org", "org-repo", "Go", 100), "stargazerCount", 3),
	}
	page1 := []any{
		withRepoFields(repoJSON("tiennm99", "second", "Python", 100), "stargazerCount", 2),
	}
	c, f := newFakeClient(t, func(call fakeCall) fakeReply {
		if call.str("after") == "" {
			return dataReply(t, map[string]any{"user": profileUser("tiennm99", "Tien", 10, page0, true, "cursor-1")})
		}
		// $first is false here, so GitHub leaves the included fields out.
		u := profileUser("tiennm99", "Overwritten", 999, page1, false, "")
		for _, k := range []string{"followers", "pullRequests", "issues", "contributionsCollection"} {
			delete(u, k)
		}
		return dataReply(t, map[string]any{"user": u})
	})
	var warned []string
	c.warnf = func(f string, a ...any) { warned = append(warned, fmt.Sprintf(f, a...)) }

	// The login is typed with different casing than the account's own.
	p, err := c.FetchProfile(context.Background(), "TienNM99", FetchOptions{})
	if err != nil {
		t.Fatalf("FetchProfile: %v", err)
	}

	if p.Login != "tiennm99" {
		t.Errorf("Login = %q, want the canonical tiennm99", p.Login)
	}
	if p.Name != "Tien" || p.Followers != 10 {
		t.Errorf("Name/Followers = %q/%d, want page-0 values Tien/10", p.Name, p.Followers)
	}
	if len(p.DailyContributions) != 2 || len(p.ContributionYears) != 2 {
		t.Errorf("daily = %d, years = %d; want 2 and 2", len(p.DailyContributions), len(p.ContributionYears))
	}
	if p.TotalPRsLastYear != 5 || p.TotalIssuesLastYear != 2 || p.TotalReviews != 6 {
		t.Errorf("last-year PRs/issues/reviews = %d/%d/%d, want 5/2/6", p.TotalPRsLastYear, p.TotalIssuesLastYear, p.TotalReviews)
	}
	if p.TotalPRs != 7 || p.TotalIssues != 3 {
		t.Errorf("all-time PRs/issues = %d/%d, want 7/3", p.TotalPRs, p.TotalIssues)
	}
	// Kept: own, second. Dropped: fork, private, org-repo.
	if p.RepoCount != 2 || p.TotalStars != 7 {
		t.Errorf("repos/stars = %d/%d, want 2/7", p.RepoCount, p.TotalStars)
	}
	// Bytes from the kept repos: own Go, second Python.
	if len(p.LanguagesBySize) != 2 || p.LanguagesBySize[0].Name != "Go" || p.LanguagesBySize[0].Value != 100 {
		t.Errorf("LanguagesBySize = %+v, want Go 100 then Python 100", p.LanguagesBySize)
	}

	calls := f.callsFor(profileQuery)
	if len(calls) != 2 {
		t.Fatalf("profile requests = %d, want 2 pages", len(calls))
	}
	if calls[0].str("after") != "" || calls[1].str("after") != "cursor-1" {
		t.Errorf("after cursors = %q, %q; want none then cursor-1", calls[0].str("after"), calls[1].str("after"))
	}
	if calls[0].Vars["first"] != true || calls[1].Vars["first"] != false {
		t.Errorf("first = %v, %v; want true then false", calls[0].Vars["first"], calls[1].Vars["first"])
	}
	if n := strings.Count(profileQuery, "@include(if: $first)"); n != 4 {
		t.Errorf("profileQuery limits %d fields to the first page, want 4", n)
	}
	if len(warned) > 0 {
		t.Errorf("warnings = %q, want none", warned)
	}
}

// TestFetchProfileWarnsPastTheRepoCeiling: the cards of an account with more
// repos than the walk reads must not pass as complete.
func TestFetchProfileWarnsPastTheRepoCeiling(t *testing.T) {
	c, f := newFakeClient(t, func(fakeCall) fakeReply {
		u := profileUser("tiennm99", "Tien", 1, nil, true, "next")
		u["repositories"].(map[string]any)["totalCount"] = 1149
		return dataReply(t, map[string]any{"user": u})
	})
	var warned []string
	c.warnf = func(f string, a ...any) { warned = append(warned, fmt.Sprintf(f, a...)) }
	if _, err := c.FetchProfile(context.Background(), "tiennm99", FetchOptions{}); err != nil {
		t.Fatalf("FetchProfile: %v", err)
	}
	if n := len(f.callsFor(profileQuery)); n != 10 {
		t.Errorf("profile requests = %d, want 10", n)
	}
	if len(warned) != 1 || !strings.Contains(warned[0], "1149") {
		t.Errorf("warnings = %q, want one with the full count", warned)
	}
}

func TestFetchProfileKeepsOwnReposWhenLoginCasingDiffers(t *testing.T) {
	repos := []any{withRepoFields(repoJSON("tiennm99", "own", "Go", 100), "stargazerCount", 4)}
	c, _ := newFakeClient(t, func(fakeCall) fakeReply {
		return dataReply(t, map[string]any{"user": profileUser("tiennm99", "Tien", 1, repos, false, "")})
	})
	p, err := c.FetchProfile(context.Background(), "TIENNM99", FetchOptions{})
	if err != nil {
		t.Fatalf("FetchProfile: %v", err)
	}
	if p.RepoCount != 1 || p.TotalStars != 4 {
		t.Errorf("repos/stars = %d/%d, want 1/4", p.RepoCount, p.TotalStars)
	}
	if len(p.TopRepos) != 1 || p.TopRepos[0].Owner != "tiennm99" {
		t.Errorf("TopRepos = %+v, want one repo owned by tiennm99", p.TopRepos)
	}
}

func TestFetchProfileReportsMissingUser(t *testing.T) {
	c, _ := newFakeClient(t, func(fakeCall) fakeReply {
		return dataReply(t, map[string]any{"user": nil})
	})
	_, err := c.FetchProfile(context.Background(), "nobody", FetchOptions{})
	if err == nil || !strings.Contains(err.Error(), "user not found") {
		t.Fatalf("err = %v, want \"user not found\"", err)
	}
}
