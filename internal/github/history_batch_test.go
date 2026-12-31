package github

import (
	"context"
	"fmt"
	"math/rand"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// storeCommit is one commit in the fake store, both dates set.
type storeCommit struct {
	committed, authored time.Time
}

// storeRepo is one repository in the fake store.
type storeRepo struct {
	owner, name string
	commits     []storeCommit
	langs       []LangEdge
	noBranch    bool
	// notFoundFrom makes every page from this one (1-based) NOT_FOUND, as a
	// repo deleted mid-walk; 0 never.
	notFoundFrom int
	// forbidden answers every page with a FORBIDDEN error.
	forbidden bool
	// failBatched answers 502 whenever the repo is asked inside a batch.
	failBatched bool
	// oddBatched answers an unexplained alias error inside a batch.
	oddBatched bool
}

// historyStore answers commitHistoryQuery (and, through the fake's batch
// adapter, every batched history query) from a fixed set of repos.
func historyStore(t *testing.T, repos []*storeRepo) func(fakeCall) fakeReply {
	byKey := map[string]*storeRepo{}
	for _, r := range repos {
		byKey[r.owner+"/"+r.name] = r
	}
	return func(call fakeCall) fakeReply {
		if call.Query != commitHistoryQuery {
			t.Errorf("unexpected query %.40q", call.Query)
			return fakeReply{Status: 500}
		}
		r := byKey[call.str("owner")+"/"+call.str("repo")]
		offset := 0
		if a := call.str("after"); a != "" {
			offset, _ = strconv.Atoi(strings.TrimPrefix(a, "p"))
		}
		page := offset/100 + 1
		switch {
		case r == nil || (r.notFoundFrom > 0 && page >= r.notFoundFrom):
			return fakeReply{Body: `{"data":{"repository":null},"errors":[{"type":"NOT_FOUND","path":["repository"],"message":"Could not resolve to a Repository."}]}`}
		case r.forbidden:
			return fakeReply{Body: `{"data":{"repository":null},"errors":[{"type":"FORBIDDEN","path":["repository"],"message":"forbidden"}]}`}
		case call.Batched && r.failBatched:
			return fakeReply{Status: 502, Body: "bad gateway"}
		case call.Batched && r.oddBatched:
			return fakeReply{Body: `{"data":{"repository":null},"errors":[{"type":"INTERNAL","path":["repository"],"message":"something went wrong"}]}`}
		case r.noBranch:
			return dataReply(t, map[string]any{"repository": map[string]any{"defaultBranchRef": nil}})
		}
		end := min(offset+100, len(r.commits))
		nodes := []any{}
		for _, c := range r.commits[offset:end] {
			nodes = append(nodes, map[string]any{
				"committedDate": c.committed.Format(time.RFC3339),
				"authoredDate":  c.authored.Format(time.RFC3339),
			})
		}
		return dataReply(t, map[string]any{"repository": map[string]any{
			"defaultBranchRef": map[string]any{"target": map[string]any{"history": map[string]any{
				"pageInfo": map[string]any{"hasNextPage": end < len(r.commits), "endCursor": fmt.Sprintf("p%d", end)},
				"nodes":    nodes,
			}}},
		}})
	}
}

var storeNow = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

// randomRepos builds an account: newest-first histories that cross the
// year boundary, out-of-order dates, rebases that move commit dates past
// author dates, and the same language with different colours in different
// repos, so the colour kept depends on seed order.
func randomRepos(rng *rand.Rand, withFaults bool) []*storeRepo {
	langs := []string{"Go", "JavaScript", "Python", "Java"}
	n := 1 + rng.Intn(25)
	repos := make([]*storeRepo, 0, n)
	for i := 0; i < n; i++ {
		r := &storeRepo{owner: "tiennm99", name: fmt.Sprintf("repo%d", i)}
		if rng.Intn(4) == 0 {
			r.owner = fmt.Sprintf("org%d", rng.Intn(3))
		}
		for j := 0; j < rng.Intn(3); j++ {
			l := langs[rng.Intn(len(langs))]
			r.langs = append(r.langs, LangEdge{Name: l, Color: fmt.Sprintf("#%s%d", l, i), Bytes: int64(1 + rng.Intn(1000))})
		}
		// Up to 17 pages; some exactly on a page boundary.
		count := rng.Intn(1700)
		if rng.Intn(5) == 0 {
			count = 100 * rng.Intn(18)
		}
		t := storeNow.Add(-time.Duration(rng.Intn(48)) * time.Hour)
		for j := 0; j < count; j++ {
			t = t.Add(-time.Duration(rng.Intn(30*60)) * time.Minute)
			committed := t
			if rng.Intn(40) == 0 {
				// A commit merged from an old branch, out of order.
				committed = t.AddDate(-2, 0, 0)
			}
			authored := committed
			if rng.Intn(5) == 0 {
				authored = committed.Add(-time.Duration(rng.Intn(400*24)) * time.Hour)
			}
			r.commits = append(r.commits, storeCommit{committed: committed, authored: authored})
		}
		if withFaults {
			switch rng.Intn(12) {
			case 0:
				r.noBranch = true
			case 1:
				r.notFoundFrom = 1 + rng.Intn(3)
			case 2:
				r.failBatched = true
			case 3:
				r.oddBatched = true
			}
		}
		repos = append(repos, r)
	}
	return repos
}

// seedsOf lists the store's repos as seeds. Every third one has no primary
// language, so without a byte breakdown its commits credit no language.
func seedsOf(repos []*storeRepo) []RepoInfo {
	out := make([]RepoInfo, 0, len(repos))
	for i, r := range repos {
		s := RepoInfo{Owner: r.owner, Name: r.name, Languages: r.langs}
		if i%3 != 2 {
			s.PrimaryLanguage, s.PrimaryColor = "Go", "#go-"+r.name
		}
		out = append(out, s)
	}
	return out
}

// walkResult is everything FetchProductive leaves behind.
type walkResult struct {
	punch    [7][24]int
	langs    []LangStat
	withLang int
	recent   []RecentRepo
	warnings []string
	err      string
	requests int
}

func runWalk(t *testing.T, repos []*storeRepo, batch, maxPerRepo int, dateBy CommitDate) walkResult {
	t.Helper()
	c, f := newFakeClient(t, historyStore(t, repos))
	c.now = func() time.Time { return storeNow }
	c.historyBatch = batch
	var res walkResult
	c.warnf = func(format string, a ...any) { res.warnings = append(res.warnings, fmt.Sprintf(format, a...)) }
	p := &Profile{Login: "tiennm99", ID: "U_1"}
	if err := c.FetchProductive(context.Background(), p, seedsOf(repos), time.FixedZone("UTC+7", 7*3600), maxPerRepo, dateBy); err != nil {
		res.err = err.Error()
	}
	res.punch = p.PunchCard
	res.langs = p.CommitsByLanguage
	res.withLang = p.CommitsWithLanguage
	res.recent = p.RecentRepos
	f.mu.Lock()
	res.requests = len(f.calls)
	f.mu.Unlock()
	return res
}

// TestBatchedHistoryMatchesSerial runs many random accounts through the
// one-repo-per-request walk and through batches of several sizes, and wants
// the same punch card, language stats (order and colours included), recent
// repos (order and cap marks included) and warnings from each.
func TestBatchedHistoryMatchesSerial(t *testing.T) {
	rng := rand.New(rand.NewSource(20261209))
	var sawCapped, sawUncredited atomic.Bool
	check := func(t *testing.T, account int, repos []*storeRepo) {
		for _, cap := range []int{0, 1, 100, 150, 500} {
			for _, by := range []CommitDate{CommitterDate, AuthorDate} {
				want := runWalk(t, repos, 1, cap, by)
				if want.err != "" {
					t.Fatalf("account %d: serial walk failed: %s", account, want.err)
				}
				total := 0
				for _, day := range want.punch {
					for _, n := range day {
						total += n
					}
				}
				if want.withLang < total {
					sawUncredited.Store(true)
				}
				for _, r := range want.recent {
					if r.Capped {
						sawCapped.Store(true)
					}
				}
				for _, k := range []int{2, 3, 7, 10} {
					got := runWalk(t, repos, k, cap, by)
					name := fmt.Sprintf("account %d, cap %d, date %d, batch %d", account, cap, by, k)
					if got.err != "" {
						t.Fatalf("%s: %s", name, got.err)
					}
					if got.punch != want.punch {
						t.Errorf("%s: punch card differs", name)
					}
					if !reflect.DeepEqual(got.langs, want.langs) {
						t.Errorf("%s: languages = %+v, want %+v", name, got.langs, want.langs)
					}
					if got.withLang != want.withLang {
						t.Errorf("%s: commits with a language = %d, want %d", name, got.withLang, want.withLang)
					}
					if !reflect.DeepEqual(got.recent, want.recent) {
						t.Errorf("%s: recent repos = %+v, want %+v", name, got.recent, want.recent)
					}
					if !reflect.DeepEqual(got.warnings, want.warnings) {
						t.Errorf("%s: warnings = %q, want %q", name, got.warnings, want.warnings)
					}
				}
			}
		}
	}
	// The group returns once its parallel subtests have finished.
	t.Run("accounts", func(t *testing.T) {
		for account := 0; account < 15; account++ {
			repos := randomRepos(rng, account%2 == 1)
			t.Run(strconv.Itoa(account), func(t *testing.T) {
				t.Parallel()
				check(t, account, repos)
			})
		}
	})
	if !sawCapped.Load() || !sawUncredited.Load() {
		t.Errorf("accounts covered capped repos: %v, commits without a language: %v; want both", sawCapped.Load(), sawUncredited.Load())
	}
}

func TestBatchedHistoryStopsOnTheSameFatalError(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	repos := randomRepos(rng, false)
	repos = append(repos, &storeRepo{owner: "tiennm99", name: "locked", forbidden: true})
	want := runWalk(t, repos, 1, 0, CommitterDate)
	got := runWalk(t, repos, 10, 0, CommitterDate)
	if want.err == "" || got.err != want.err {
		t.Errorf("errors = %q (batched) and %q (serial), want the same FORBIDDEN error", got.err, want.err)
	}
}

// TestBatchedHistoryRequestCount pins the cost of a heavy account: each
// round sends ceil(active / k) requests, where active is the repos still
// walking, so the count falls from one per page to about one per ten.
func TestBatchedHistoryRequestCount(t *testing.T) {
	var repos []*storeRepo
	for i := 0; i < 130; i++ {
		n := 5 + i%90 // 1 page each
		if i == 0 {
			n = 1650 // 17 pages
		}
		r := &storeRepo{owner: "tiennm99", name: fmt.Sprintf("r%d", i)}
		for j := 0; j < n; j++ {
			c := storeNow.Add(-time.Duration(j+1) * time.Hour)
			r.commits = append(r.commits, storeCommit{committed: c, authored: c})
		}
		repos = append(repos, r)
	}
	serial := runWalk(t, repos, 1, 0, CommitterDate)
	if serial.requests != 129+17 {
		t.Fatalf("serial requests = %d, want %d", serial.requests, 129+17)
	}
	got := runWalk(t, repos, 10, 0, CommitterDate)
	// Round 1: 130 repos in 13 requests; rounds 2-17: the long repo alone.
	if want := 13 + 16; got.requests != want {
		t.Errorf("batched requests = %d, want %d", got.requests, want)
	}
	if got.punch != serial.punch || !reflect.DeepEqual(got.langs, serial.langs) ||
		got.withLang != serial.withLang || !reflect.DeepEqual(got.recent, serial.recent) {
		t.Error("batched walk changed the cards")
	}
}

// TestBatchedHistoryStopsOnARateLimit: a limit that one wait does not lift
// ends the walk with the serial walk's error, with no smaller batches sent
// while GitHub is limiting.
func TestBatchedHistoryStopsOnARateLimit(t *testing.T) {
	var seeds []RepoInfo
	for i := 0; i < 10; i++ {
		seeds = append(seeds, RepoInfo{Owner: "tiennm99", Name: fmt.Sprintf("r%d", i)})
	}
	reset := strconv.FormatInt(time.Now().Add(40*time.Minute).Unix(), 10)
	for name, tc := range map[string]struct {
		reply         fakeReply
		calls, sleeps int
	}{
		"primary, reset too far away": {fakeReply{Status: 403, Header: headers("X-RateLimit-Remaining", "0", "X-RateLimit-Reset", reset)}, 1, 0},
		"secondary, persistent":       {fakeReply{Status: 403, Header: headers("Retry-After", "60"), Body: "slow down"}, 2, 1},
		"RATE_LIMITED inside a 200":   {fakeReply{Body: `{"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded"}]}`}, 2, 1},
	} {
		t.Run(name, func(t *testing.T) {
			run := func(batch int) (string, *fakeGitHub) {
				c, f := newFakeClient(t, func(fakeCall) fakeReply { return tc.reply })
				c.historyBatch = batch
				err := c.FetchProductive(context.Background(), &Profile{Login: "tiennm99", ID: "U_1"}, seeds, time.UTC, 0, CommitterDate)
				if err == nil {
					t.Fatalf("batch %d: want an error", batch)
				}
				return err.Error(), f
			}
			got, f := run(10)
			if len(f.calls) != tc.calls || len(f.sleeps) != tc.sleeps {
				t.Errorf("requests = %d, sleeps = %d; want %d and %d", len(f.calls), len(f.sleeps), tc.calls, tc.sleeps)
			}
			// The reset time is left out: the serial walk may read the clock a second
			// later. The fake also repeats a GraphQL error once per repo.
			want, _ := run(1)
			if tc.sleeps == 0 {
				want = "http 403: rate limit resets in "
			}
			if !strings.HasPrefix(got, want) {
				t.Errorf("error = %q, want the serial walk's %q", got, want)
			}
		})
	}
}

func TestBatchedHistoryHalvesAfterAFailedBatch(t *testing.T) {
	var repos []*storeRepo
	for i := 0; i < 10; i++ {
		c := storeNow.Add(-time.Hour)
		repos = append(repos, &storeRepo{owner: "tiennm99", name: fmt.Sprintf("r%d", i), commits: []storeCommit{{c, c}}})
	}
	repos[9].failBatched = true
	got := runWalk(t, repos, 10, 0, CommitterDate)
	// 10 fails; 5 ok + 5 fails; that 5 as 2 ok, 2 ok, then the last alone.
	if want := 1 + 2 + 3; got.requests != want {
		t.Errorf("requests = %d, want %d (10, then 5+5, then 2+2+1)", got.requests, want)
	}
	if got.err != "" || got.punch[storeNow.Add(-time.Hour).In(time.FixedZone("", 7*3600)).Weekday()][16] != 10 {
		t.Errorf("err = %q, punch = %v; want all ten commits", got.err, got.punch)
	}
}
