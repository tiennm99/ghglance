package card

import (
	"strings"
	"testing"
	"time"

	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
)

// series builds consecutive days from start with the given counts.
func series(start time.Time, counts ...int) []github.DailyContribution {
	out := make([]github.DailyContribution, len(counts))
	for i, n := range counts {
		out[i] = github.DailyContribution{Date: start.AddDate(0, 0, i), Count: n}
	}
	return out
}

// TestComputeStreakTotalStartsAtFirstActiveDay pins the active-days
// denominator: the all-time series opens on 1 January of the first
// contribution year, and the days before the first contribution must not
// count.
func TestComputeStreakTotalStartsAtFirstActiveDay(t *testing.T) {
	s := computeStreak(series(time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC), 0, 0, 0, 2, 0, 1, 1, 0))
	if s.Total != 5 || s.Active != 3 || s.Longest != 2 {
		t.Errorf("got total %d, active %d, longest %d; want 5, 3, 2", s.Total, s.Active, s.Longest)
	}
	if s.Current != 2 {
		t.Errorf("current = %d, want 2 (one trailing zero day is grace)", s.Current)
	}
	if z := computeStreak(series(time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC), 0, 0)); z.Total != 0 || z.Active != 0 {
		t.Errorf("all-zero series: %+v, want zero total and active", z)
	}
}

func TestActiveDaysDetailRounds(t *testing.T) {
	cases := []struct {
		active, total int
		want          string
	}{
		{805, 3258, "of 3,258 (25%)"}, // 24.7 rounds up
		{1, 3, "of 3 (33%)"},
		{1, 2, "of 2 (50%)"},
		{5, 5, "of 5 (100%)"},
		{0, 0, ""},
	}
	for _, c := range cases {
		if got := activeDaysDetail(c.active, c.total); got != c.want {
			t.Errorf("activeDaysDetail(%d, %d) = %q, want %q", c.active, c.total, got, c.want)
		}
	}
}

func TestStreakRange(t *testing.T) {
	d := func(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }
	cases := []struct {
		start, end time.Time
		want       string
	}{
		{d(2026, 3, 30), d(2026, 9, 21), "Mar 30–Sep 21"},
		{d(2025, 3, 30), d(2025, 9, 21), "Mar 30–Sep 21 2025"},
		{d(2024, 12, 30), d(2025, 1, 2), "2024–2025"},
		{d(2025, 5, 5), d(2025, 5, 5), "May 5 2025"},
		{time.Time{}, d(2025, 5, 5), ""},
	}
	for _, c := range cases {
		got := streakRange(c.start, c.end, 2026)
		if got != c.want {
			t.Errorf("streakRange(%v, %v) = %q, want %q", c.start, c.end, got, c.want)
		}
		// Each column is about 113 px wide: 18 characters at the axis font.
		if runeLen(got) > 18 {
			t.Errorf("%q is %d characters, over the 18-character column budget", got, runeLen(got))
		}
	}
	// The longest realistic form, with two-digit days in long month names.
	if got := streakRange(d(2025, 12, 10), d(2025, 12, 31), 2026); runeLen(got) > 18 {
		t.Errorf("%q is over the 18-character column budget", got)
	}
}

// TestStreakCardDetailUsesText pins the detail line to the Text colour:
// Muted is too faint for data at 10 px on several light themes.
func TestStreakCardDetailUsesText(t *testing.T) {
	th, _ := theme.Lookup("nord_bright")
	p := &github.Profile{DailyContributionsAllTime: series(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 0, 1, 1, 1)}
	data, err := streakCard{}.SVG(p, th)
	if err != nil {
		t.Fatal(err)
	}
	want := `fill="` + th.Text + `" text-anchor="middle">of 3 (100%)<`
	if !strings.Contains(string(data), want) {
		t.Errorf("missing %q in:\n%s", want, data)
	}
}
