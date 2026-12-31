package github

import (
	"context"
	"fmt"
	"math/rand"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// contribStore is an account's contributions: a count per day and the
// repos committed to on each day.
type contribStore struct {
	counts  map[string]int
	reviews map[string]int
	repos   map[string][]string // date → repo names
	// shortYear makes the calendar-only answer for this year drop a day, so
	// the whole-year check must send it back through the quarters.
	shortYear int
	// failYear makes any calendar-only request that includes this year
	// fail with a 502.
	failYear int
}

func randomContribStore(rng *rand.Rand, first, last int) *contribStore {
	s := &contribStore{counts: map[string]int{}, reviews: map[string]int{}, repos: map[string][]string{}}
	names := make([]string, 40+rng.Intn(120))
	for i := range names {
		names[i] = fmt.Sprintf("repo%d", i)
	}
	for d := time.Date(first, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() <= last && !d.After(storeNow); d = d.AddDate(0, 0, 1) {
		if rng.Intn(3) == 0 {
			continue
		}
		key := d.Format("2006-01-02")
		s.counts[key] = 1 + rng.Intn(9)
		s.reviews[key] = rng.Intn(4)
		for j := 0; j < 1+rng.Intn(3); j++ {
			s.repos[key] = append(s.repos[key], names[rng.Intn(len(names))])
		}
	}
	return s
}

// window answers one window: its days, commit and review totals and repos, the repos ordered
// by contributions (then name) and cut at the 100-repo ceiling.
func (s *contribStore) window(from, to time.Time) (days []any, total, reviews int, repos []string) {
	perRepo := map[string]int{}
	for d := from.Truncate(24 * time.Hour); !d.After(to); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		days = append(days, map[string]any{"date": key, "contributionCount": s.counts[key]})
		total += s.counts[key]
		reviews += s.reviews[key]
		for _, r := range s.repos[key] {
			perRepo[r]++
		}
	}
	for r := range perRepo {
		repos = append(repos, r)
	}
	sort.Slice(repos, func(i, j int) bool {
		if perRepo[repos[i]] != perRepo[repos[j]] {
			return perRepo[repos[i]] > perRepo[repos[j]]
		}
		return repos[i] < repos[j]
	})
	if len(repos) > maxRepositoriesPerWindow {
		repos = repos[:maxRepositoriesPerWindow]
	}
	return days, total, reviews, repos
}

func (s *contribStore) handler(t *testing.T) func(fakeCall) fakeReply {
	return func(call fakeCall) fakeReply {
		switch {
		case call.Query == contributionYearQuery:
			from, to := windowOf(t, call)
			days, total, reviews, names := s.window(from, to)
			repos := make([]any, 0, len(names))
			for _, n := range names {
				repos = append(repos, map[string]any{"repository": repoJSON("tiennm99", n, "Go", 10)})
			}
			return dataReply(t, map[string]any{"user": map[string]any{"contributionsCollection": map[string]any{
				"totalCommitContributions":            total,
				"totalPullRequestReviewContributions": reviews,
				"contributionCalendar":                map[string]any{"weeks": []any{map[string]any{"contributionDays": days}}},
				"commitContributionsByRepository":     repos,
			}}})
		case strings.HasPrefix(call.Query, "query($login: String!, $f0:"):
			k := 0
			for call.Vars[fmt.Sprintf("f%d", k)] != nil {
				k++
			}
			if call.Query != oldYearCalendarQuery(k) {
				t.Errorf("calendar query for %d years does not match oldYearCalendarQuery", k)
			}
			user := map[string]any{}
			for i := 0; i < k; i++ {
				f := call.str(fmt.Sprintf("f%d", i))
				from, _ := time.Parse(time.RFC3339, f)
				to, _ := time.Parse(time.RFC3339, call.str(fmt.Sprintf("t%d", i)))
				if from.Year() == s.failYear {
					return fakeReply{Status: 502, Body: "bad gateway"}
				}
				if !isQuarterWindow(from, to) {
					t.Errorf("calendar-only window %s..%s is not a quarter", from, to)
				}
				days, total, reviews, _ := s.window(from, to)
				if from.Year() == s.shortYear && from.Month() == time.April {
					days = days[1:]
				}
				user[fmt.Sprintf("w%d", i)] = map[string]any{
					"totalCommitContributions":            total,
					"totalPullRequestReviewContributions": reviews,
					"contributionCalendar":                map[string]any{"weeks": []any{map[string]any{"contributionDays": days}}},
				}
			}
			return dataReply(t, map[string]any{"user": user})
		}
		t.Errorf("unexpected query %.40q", call.Query)
		return fakeReply{Status: 500}
	}
}

type allTimeResult struct {
	total    int
	reviews  int
	days     []DailyContribution
	seeds    []string
	err      string
	requests int
}

// isQuarterWindow reports whether from..to is one of contributionWindows'
// quarters.
func isQuarterWindow(from, to time.Time) bool {
	if from.Day() != 1 || (from.Month()-1)%3 != 0 || from.Hour() != 0 {
		return false
	}
	return to.Equal(from.AddDate(0, 3, 0).Add(-time.Second))
}

func runAllTime(t *testing.T, s *contribStore, years []int, calendarOnlyOld bool) allTimeResult {
	t.Helper()
	c, f := newFakeClient(t, s.handler(t))
	c.now = func() time.Time { return storeNow }
	p := &Profile{Login: "tiennm99", ContributionYears: years}
	var res allTimeResult
	if err := c.fetchContributionsAllTime(context.Background(), p, FetchOptions{}, calendarOnlyOld); err != nil {
		res.err = err.Error()
	}
	res.total, res.reviews, res.days = p.TotalCommitsAllTime, p.TotalReviewsAllTime, p.DailyContributionsAllTime
	for _, r := range p.SeedRepos {
		res.seeds = append(res.seeds, r.Owner+"/"+r.Name)
	}
	sort.Strings(res.seeds)
	f.mu.Lock()
	res.requests = len(f.calls)
	f.mu.Unlock()
	return res
}

// TestCalendarOnlyOldYearsMatchQuarters wants the same all-time commit and
// review totals, the same days in the same order, and the same set of seed repos whether old
// years are read by quarter or calendar-only, including years that fall back
// to quarters after a short answer or a failed request.
func TestCalendarOnlyOldYearsMatchQuarters(t *testing.T) {
	rng := rand.New(rand.NewSource(1209))
	for account := 0; account < 20; account++ {
		first := 2012 + rng.Intn(14)
		s := randomContribStore(rng, first, 2026)
		var years []int
		for y := 2026; y >= first; y-- { // newest first, as the API lists them
			years = append(years, y)
		}
		switch account % 4 {
		case 1:
			s.shortYear = first
		case 2:
			s.failYear = first + 1
		}
		want := runAllTime(t, s, years, false)
		got := runAllTime(t, s, years, true)
		name := fmt.Sprintf("account %d (%d-2026)", account, first)
		if want.err != "" || got.err != "" {
			t.Fatalf("%s: errors %q / %q", name, want.err, got.err)
		}
		if got.total != want.total {
			t.Errorf("%s: total = %d, want %d", name, got.total, want.total)
		}
		if want.reviews == 0 || got.reviews != want.reviews {
			t.Errorf("%s: reviews = %d, want %d and not zero", name, got.reviews, want.reviews)
		}
		if !reflect.DeepEqual(got.days, want.days) {
			t.Errorf("%s: days differ (%d vs %d)", name, len(got.days), len(want.days))
		}
		if !reflect.DeepEqual(got.seeds, want.seeds) {
			t.Errorf("%s: seed set differs: %d vs %d repos", name, len(got.seeds), len(want.seeds))
		}
		if account%4 == 0 && first <= 2024 && got.requests >= want.requests {
			t.Errorf("%s: requests = %d, want fewer than %d", name, got.requests, want.requests)
		}
	}
}

func TestCalendarOnlyOldYearsRequestCount(t *testing.T) {
	s := randomContribStore(rand.New(rand.NewSource(1)), 2018, 2026)
	s.repos = map[string][]string{} // no saturation, so no month re-queries
	years := []int{2026, 2025, 2024, 2023, 2022, 2021, 2020, 2019, 2018}
	if got := runAllTime(t, s, years, false).requests; got != 36 {
		t.Errorf("quarter requests = %d, want 36", got)
	}
	// 2018-2024 in one request, then 2025 and 2026 by quarter.
	if got := runAllTime(t, s, years, true).requests; got != 1+8 {
		t.Errorf("calendar-only requests = %d, want 9", got)
	}
}

// TestOldYearCalendarsStopOnARateLimit: a request refused by a rate limit is
// neither halved nor asked again by quarter: those are refused too.
func TestOldYearCalendarsStopOnARateLimit(t *testing.T) {
	c, f := newFakeClient(t, func(fakeCall) fakeReply {
		return fakeReply{Status: 403, Header: headers("Retry-After", "60")}
	})
	c.now = func() time.Time { return storeNow }
	p := &Profile{Login: "tiennm99", ContributionYears: []int{2026, 2025, 2024, 2023, 2022, 2021, 2020}}
	if err := c.FetchContributionsAllTime(context.Background(), p, FetchOptions{}); !isRateLimitError(err) {
		t.Fatalf("err = %v, want the rate limit", err)
	}
	if len(f.calls) != 2 || len(f.sleeps) != 1 {
		t.Errorf("requests = %d, sleeps = %d; want one resend after one wait", len(f.calls), len(f.sleeps))
	}
}

func TestWholeYear(t *testing.T) {
	var days []DailyContribution
	for d := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() == 2024; d = d.AddDate(0, 0, 1) {
		days = append(days, DailyContribution{Date: d})
	}
	if !wholeYear(days, 2024) {
		t.Error("a full leap year was rejected")
	}
	if wholeYear(days[1:], 2024) || wholeYear(days[:365], 2024) || wholeYear(days, 2023) {
		t.Error("an incomplete or wrong year was accepted")
	}
}
