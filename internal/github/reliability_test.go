package github

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestQueryRetriesTransientFailures(t *testing.T) {
	for _, status := range []int{500, 502, 503, 504} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			c, f := newFakeClient(t, sequence(fakeReply{Status: status, Body: "gateway"}, fakeReply{Body: okBody}))
			if err := c.query(context.Background(), "q", nil, nil); err != nil {
				t.Fatalf("query: %v, want success after one resend", err)
			}
			if len(f.calls) != 2 || len(f.sleeps) != 1 {
				t.Errorf("requests = %d, sleeps = %d; want 2 and 1", len(f.calls), len(f.sleeps))
			}
		})
	}
}

const serverFaultText = "Something went wrong while executing your query. Please include `AB12:34CD` when reporting this issue."

func TestQueryRetriesServerFaultInside200(t *testing.T) {
	for _, typ := range []string{"", `"type":"INTERNAL",`} {
		fault := fakeReply{Body: `{"data":null,"errors":[{` + typ + `"message":"` + serverFaultText + `"}]}`}
		c, f := newFakeClient(t, sequence(fault, fakeReply{Body: okBody}))
		if err := c.query(context.Background(), "q", nil, nil); err != nil {
			t.Fatalf("type %q: %v, want success after one resend", typ, err)
		}
		if len(f.calls) != 2 || len(f.sleeps) != 1 {
			t.Errorf("type %q: requests = %d, sleeps = %d; want 2 and 1", typ, len(f.calls), len(f.sleeps))
		}

		c, f = newFakeClient(t, func(fakeCall) fakeReply { return fault })
		err := c.query(context.Background(), "q", nil, nil)
		if err == nil || err.Error() != "graphql: "+serverFaultText {
			t.Errorf("type %q: err = %v, want GitHub's own message", typ, err)
		}
		if len(f.calls) != maxTransientAttempts {
			t.Errorf("type %q: requests = %d, want %d", typ, len(f.calls), maxTransientAttempts)
		}

		// A batch is sent once: its caller re-asks the parts that failed.
		c, f = newFakeClient(t, func(fakeCall) fakeReply { return fault })
		if _, errs, err := c.queryPartial(context.Background(), "q", nil); err != nil || len(errs) != 1 || len(f.calls) != 1 {
			t.Errorf("type %q: partial = %v, %v after %d requests; want the errors after 1", typ, errs, err, len(f.calls))
		}
	}
}

// TestGraphQLErrorHidesNames: the error goes to a log that may be public, so
// it must not name an org whose membership the user hides.
func TestGraphQLErrorHidesNames(t *testing.T) {
	for _, tc := range []struct{ typ, path, msg, want string }{
		{"FORBIDDEN", `["repository"]`, "`secret-org` forbids access via a personal access token (classic).", "(hidden) forbids access via a personal access token (classic)."},
		{"FORBIDDEN", `[]`, "The 'secret-org' organization forbids access.", "The (hidden) organization forbids access."},
		{"NOT_FOUND", `["r3"]`, "Could not resolve to a Repository with the name 'secret-org/x.y'.", "Could not resolve to a Repository with the name (hidden)."},
		{"NOT_FOUND", `["user"]`, "Could not resolve to a User with the login of 'typo'.", "Could not resolve to a User with the login of 'typo'."},
		{"undefinedField", `["query"]`, "Field 'x' doesn't exist on type 'Y'", "Field 'x' doesn't exist on type 'Y'"},
	} {
		c, _ := newFakeClient(t, func(fakeCall) fakeReply {
			return fakeReply{Body: `{"errors":[{"type":"` + tc.typ + `","path":` + tc.path + `,"message":"` + tc.msg + `"}]}`}
		})
		if err := c.query(context.Background(), "q", nil, nil); err == nil || err.Error() != "graphql: "+tc.want {
			t.Errorf("err = %v, want %q", err, tc.want)
		}
	}
}

func TestQueryGivesUpAfterThreeTransientFailures(t *testing.T) {
	c, f := newFakeClient(t, func(fakeCall) fakeReply { return fakeReply{Status: 504, Body: "timeout"} })
	err := c.query(context.Background(), "q", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "http 504") {
		t.Fatalf("err = %v, want http 504", err)
	}
	if len(f.calls) != maxTransientAttempts || len(f.sleeps) != maxTransientAttempts-1 {
		t.Errorf("requests = %d, sleeps = %d; want %d and %d", len(f.calls), len(f.sleeps), maxTransientAttempts, maxTransientAttempts-1)
	}
}

func TestRESTRetriesTransientFailures(t *testing.T) {
	c, f := newFakeClient(t, sequence(fakeReply{Status: 502}, fakeReply{Body: `[]`}))
	var out []any
	if err := c.restGet(context.Background(), "/x", &out); err != nil {
		t.Fatalf("restGet: %v", err)
	}
	if len(f.calls) != 2 {
		t.Errorf("requests = %d, want 2", len(f.calls))
	}
}

func TestStatsCountsRequestsAndRateLimit(t *testing.T) {
	c, _ := newFakeClient(t, sequence(
		fakeReply{Status: 502},
		fakeReply{Body: okBody, Header: headers("X-RateLimit-Used", "42", "X-RateLimit-Limit", "5000", "X-RateLimit-Resource", "graphql")},
	))
	if err := c.query(context.Background(), "q", nil, nil); err != nil {
		t.Fatalf("query: %v", err)
	}
	s := c.Stats()
	if s.Requests != 2 || !s.HaveRateLimit || s.RateLimitUsed != 42 || s.RateLimit != 5000 || s.RateLimitResource != "graphql" {
		t.Errorf("stats = %+v", s)
	}
	copied := *c
	if err := copied.query(context.Background(), "q", nil, nil); err != nil {
		t.Fatalf("query on copy: %v", err)
	}
	if c.Stats().Requests != 3 {
		t.Errorf("requests = %d, want a copy of the client to count into the same stats", c.Stats().Requests)
	}
}

func TestFetchProductiveSkipsRepoNotFound(t *testing.T) {
	recent := time.Now().UTC().AddDate(0, 0, -1)
	c, _ := newFakeClient(t, func(call fakeCall) fakeReply {
		if call.str("repo") == "gone" {
			return fakeReply{Body: `{"data":{"repository":null},"errors":[{"type":"NOT_FOUND","path":["repository"],"message":"Could not resolve to a Repository with the name 'tiennm99/gone'."}]}`}
		}
		return historyReply(t, []time.Time{recent}, false, "")
	})
	var warned []string
	c.warnf = func(f string, a ...any) { warned = append(warned, fmt.Sprintf(f, a...)) }

	p := &Profile{Login: "tiennm99", ID: "U_1"}
	repos := []RepoInfo{{Name: "a"}, {Name: "gone"}, {Name: "b"}}
	if err := c.FetchProductive(context.Background(), p, repos, time.UTC, 0, CommitterDate); err != nil {
		t.Fatalf("FetchProductive: %v, want the missing repo skipped", err)
	}
	if got := p.PunchCard[recent.Weekday()][recent.Hour()]; got != 2 {
		t.Errorf("punch card slot = %d, want the commits of the repos on both sides", got)
	}
	if len(warned) != 1 || !strings.Contains(warned[0], "skipped 1") || strings.Contains(warned[0], "gone") {
		t.Errorf("warnings = %q, want one count that does not name the repo", warned)
	}
}

func TestFetchProductiveStopsOnOtherGraphQLErrors(t *testing.T) {
	c, _ := newFakeClient(t, func(fakeCall) fakeReply {
		return fakeReply{Body: `{"errors":[{"type":"FORBIDDEN","path":["repository"],"message":"no access"}]}`}
	})
	p := &Profile{Login: "tiennm99", ID: "U_1"}
	if err := c.FetchProductive(context.Background(), p, []RepoInfo{{Name: "a"}}, time.UTC, 0, CommitterDate); err == nil {
		t.Fatal("want a FORBIDDEN error to stop the walk")
	}
}

func TestFetchProductiveDatesByAuthorDate(t *testing.T) {
	authored := time.Now().UTC().AddDate(0, 0, -20).Truncate(time.Hour).Add(-5 * time.Hour)
	committed := authored.AddDate(0, 0, 3).Add(7 * time.Hour) // a later rebase
	oldAuthored := time.Now().UTC().AddDate(-2, 0, 0)
	reply := dataReply(t, map[string]any{"repository": map[string]any{
		"defaultBranchRef": map[string]any{"target": map[string]any{"history": map[string]any{
			"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""},
			"nodes": []any{
				map[string]any{"committedDate": committed.Format(time.RFC3339), "authoredDate": authored.Format(time.RFC3339)},
				// Rebased recently but written two years ago: outside the year by author date.
				map[string]any{"committedDate": committed.Format(time.RFC3339), "authoredDate": oldAuthored.Format(time.RFC3339)},
			},
		}}},
	}})

	for name, tc := range map[string]struct {
		by    CommitDate
		slot  time.Time
		total int
	}{
		"committer": {CommitterDate, committed, 2},
		"author":    {AuthorDate, authored, 1},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := newFakeClient(t, func(fakeCall) fakeReply { return reply })
			p := &Profile{Login: "tiennm99", ID: "U_1"}
			if err := c.FetchProductive(context.Background(), p, []RepoInfo{{Name: "a"}}, time.UTC, 0, tc.by); err != nil {
				t.Fatalf("FetchProductive: %v", err)
			}
			if got := p.PunchCard[tc.slot.Weekday()][tc.slot.Hour()]; got != tc.total {
				t.Errorf("slot %s %02d:00 = %d, want %d", tc.slot.Weekday(), tc.slot.Hour(), got, tc.total)
			}
		})
	}
}

func TestCollectStrictCardStagesFailsOnCardStageFailure(t *testing.T) {
	base := collectFake(t, false, 0)
	c, _ := newFixtureClient(t, func(call fakeCall) fakeReply {
		if call.Query == outsidePRsQuery {
			return fakeReply{Status: 500, Body: "search down"}
		}
		return base(call)
	})
	_, err := Collect(context.Background(), c, "tiennm99", CollectConfig{Strict: true, StrictCardStages: true})
	if err == nil || !strings.Contains(err.Error(), "fetch outside PRs") {
		t.Fatalf("err = %v, want the outside-PRs failure to be fatal", err)
	}
}

func TestQueryRetriesTruncatedBody(t *testing.T) {
	c, f := newFakeClient(t, sequence(fakeReply{Body: `{"data":{"us`}, fakeReply{Body: okBody}))
	if err := c.query(context.Background(), "q", nil, nil); err != nil {
		t.Fatalf("query: %v, want success after resending the cut-short reply", err)
	}
	if len(f.calls) != 2 {
		t.Errorf("requests = %d, want 2", len(f.calls))
	}
}
