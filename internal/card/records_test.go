package card

import (
	"strings"
	"testing"
	"time"

	"github.com/tiennm99/ghglance/internal/github"
	"github.com/tiennm99/ghglance/internal/theme"
)

// dayAt is a tiny helper so fixtures stay readable.
func dayAt(y int, m time.Month, d, count int) github.DailyContribution {
	return github.DailyContribution{
		Date:  time.Date(y, m, d, 0, 0, 0, 0, time.UTC),
		Count: count,
	}
}

func TestPeakDay(t *testing.T) {
	cases := []struct {
		name      string
		days      []github.DailyContribution
		wantCount int
		wantDate  time.Time
	}{
		{"empty", nil, 0, time.Time{}},
		{"all zero", []github.DailyContribution{dayAt(2025, 1, 1, 0), dayAt(2025, 1, 2, 0)}, 0, time.Time{}},
		{"single peak", []github.DailyContribution{dayAt(2025, 1, 1, 5), dayAt(2025, 1, 2, 12), dayAt(2025, 1, 3, 3)}, 12, time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"tie picks earliest", []github.DailyContribution{dayAt(2025, 1, 1, 7), dayAt(2025, 1, 2, 7)}, 7, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
		{"skip zero-date pad", []github.DailyContribution{{}, dayAt(2025, 1, 5, 9)}, 9, time.Date(2025, 1, 5, 0, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotCount, gotDate := peakDay(c.days)
			if gotCount != c.wantCount || !gotDate.Equal(c.wantDate) {
				t.Errorf("peakDay = (%d, %v), want (%d, %v)", gotCount, gotDate, c.wantCount, c.wantDate)
			}
		})
	}
}

func TestPeakMonth(t *testing.T) {
	cases := []struct {
		name      string
		days      []github.DailyContribution
		wantCount int
		wantDate  time.Time
	}{
		{"empty", nil, 0, time.Time{}},
		{"all zero", []github.DailyContribution{dayAt(2025, 1, 1, 0)}, 0, time.Time{}},
		{
			"two months, second wins",
			[]github.DailyContribution{
				dayAt(2025, 1, 1, 5), dayAt(2025, 1, 2, 5),
				dayAt(2025, 2, 1, 100),
			},
			100, time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			"tie picks earliest month",
			[]github.DailyContribution{
				dayAt(2025, 1, 5, 10),
				dayAt(2025, 2, 5, 10),
			},
			10, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			"month total sums correctly",
			[]github.DailyContribution{
				dayAt(2025, 3, 1, 4), dayAt(2025, 3, 15, 6), dayAt(2025, 3, 31, 2),
				dayAt(2025, 4, 1, 11),
			},
			12, time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotCount, gotDate := peakMonth(c.days)
			if gotCount != c.wantCount || !gotDate.Equal(c.wantDate) {
				t.Errorf("peakMonth = (%d, %v), want (%d, %v)", gotCount, gotDate, c.wantCount, c.wantDate)
			}
		})
	}
}

func TestFirstActiveDay(t *testing.T) {
	cases := []struct {
		name string
		days []github.DailyContribution
		want time.Time
	}{
		{"empty", nil, time.Time{}},
		{"all zero", []github.DailyContribution{dayAt(2025, 1, 1, 0), dayAt(2025, 1, 2, 0)}, time.Time{}},
		{"first nonzero", []github.DailyContribution{dayAt(2025, 1, 1, 0), dayAt(2025, 1, 2, 3), dayAt(2025, 1, 3, 7)}, time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := firstActiveDay(c.days)
			if !got.Equal(c.want) {
				t.Errorf("firstActiveDay = %v, want %v", got, c.want)
			}
		})
	}
}

func TestPeakWeek(t *testing.T) {
	days := []github.DailyContribution{
		dayAt(2026, 4, 5, 3),  // Sunday
		dayAt(2026, 4, 6, 4),  // Monday
		dayAt(2026, 4, 7, 5),  // Tuesday
		dayAt(2026, 4, 13, 8), // next Monday
	}
	if n, d := peakWeek(days, time.Monday); n != 9 || !d.Equal(time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("monday weeks: got %d from %s, want 9 from 2026-04-06", n, d.Format("2006-01-02"))
	}
	if n, d := peakWeek(days, time.Sunday); n != 12 || !d.Equal(time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("sunday weeks: got %d from %s, want 12 from 2026-04-05", n, d.Format("2006-01-02"))
	}
	if n, d := peakWeek(nil, time.Sunday); n != 0 || !d.IsZero() {
		t.Errorf("empty: got %d, %v", n, d)
	}
}

func TestPeakYear(t *testing.T) {
	days := []github.DailyContribution{dayAt(2024, 1, 1, 5), dayAt(2025, 6, 1, 9), dayAt(2025, 7, 1, 1)}
	if n, y := peakYear(days); n != 10 || y != 2025 {
		t.Errorf("peakYear = %d in %d, want 10 in 2025", n, y)
	}
}

func TestRecordsCardSVG(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{
		CreatedAt: time.Date(2017, 9, 1, 0, 0, 0, 0, time.UTC),
		DailyContributionsAllTime: []github.DailyContribution{
			dayAt(2017, 9, 5, 1),
			dayAt(2017, 9, 6, 0),
			dayAt(2026, 4, 18, 88),
			dayAt(2026, 5, 1, 13),
		},
		CommitReposAllTime: []github.RepoCommits{
			{Repo: github.RepoInfo{Owner: "golang", Name: "go"}, Commits: 1234},
		},
	}

	svg, err := recordsCard{}.SVG(p, th)
	if err != nil {
		t.Fatalf("SVG err: %v", err)
	}
	out := string(svg)

	mustContain := []string{
		"Records (all time)",
		"Best day", "88 on 2026-04-18",
		"Best month", "in Apr 2026",
		"First contribution", "2017-09-05",
		"Best week",
		"Busiest year", "101 in 2026",
		"Most-committed repo", "golang/go (1.2k)",
	}
	for _, s := range mustContain {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q in SVG", s)
		}
	}
}

func TestRecordsCardEmptyProfile(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	svg, err := recordsCard{}.SVG(&github.Profile{}, th)
	if err != nil {
		t.Fatalf("empty SVG err: %v", err)
	}
	out := string(svg)
	// All six labels still present; values fall back to em-dash.
	for _, label := range []string{"Best day", "Best week", "Best month", "Busiest year", "First contribution", "Most-committed repo"} {
		if !strings.Contains(out, label) {
			t.Errorf("empty profile missing label %q", label)
		}
	}
	if !strings.Contains(out, "—") {
		t.Error("empty profile should emit em-dash placeholder")
	}
}
