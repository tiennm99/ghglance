package card

import (
	"strings"
	"testing"
	"time"

	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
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
	}

	svg, err := recordsCard{}.SVG(p, th)
	if err != nil {
		t.Fatalf("SVG err: %v", err)
	}
	out := string(svg)

	mustContain := []string{
		"Contribution Records",
		"Best day", ">Apr 18, 2026</tspan>", ">88</tspan>",
		"Best month", ">Apr 2026</tspan>",
		"Best week", ">week of Apr 12, 2026</tspan>",
	}
	for _, s := range mustContain {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q in SVG", s)
		}
	}
	// Rows other cards already show must stay off.
	for _, gone := range []string{"Busiest year", "First contribution", "Most-committed repo"} {
		if strings.Contains(out, gone) {
			t.Errorf("records card still prints %q", gone)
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
	// All three labels still present; values fall back to em-dash.
	for _, label := range []string{"Best day", "Best week", "Best month"} {
		if !strings.Contains(out, label) {
			t.Errorf("empty profile missing label %q", label)
		}
	}
	if !strings.Contains(out, "—") {
		t.Error("empty profile should emit em-dash placeholder")
	}
}

// TestRecordsRowsFitBesideLabels guards the end-anchored note and value,
// which TestCardsFitFrame cannot measure because the <text> holds tspans: at
// the 0.6 em estimate, even a 10-digit count and its note must start right of
// the longest label, the week note dropping its prefix to make room.
func TestRecordsRowsFitBesideLabels(t *testing.T) {
	var days []github.DailyContribution
	start := time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 7; i++ {
		days = append(days, github.DailyContribution{Date: start.AddDate(0, 0, i), Count: 300_000_000})
	}
	rows := buildRecordRows(&github.Profile{DailyContributionsAllTime: days, WeekStart: time.Monday})
	for _, r := range rows {
		if !recordFits(r) {
			t.Errorf("%s: note %q and value %q overlap the label", r.label, r.note, r.value)
		}
	}
	if rows[1].note != "Sep 28, 2026" {
		t.Errorf("week note = %q, want the short form for a 10-digit count", rows[1].note)
	}
	small := buildRecordRows(&github.Profile{DailyContributionsAllTime: days[:1], WeekStart: time.Monday})
	if small[1].note != "week of Sep 28, 2026" {
		t.Errorf("week note = %q, want the full form", small[1].note)
	}
}
