package card

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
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
		{d(2024, 12, 30), d(2025, 1, 2), "Dec 30–Jan 2 2025"},
		{d(2025, 12, 30), d(2026, 1, 2), "Dec 30–Jan 2"},
		{d(2024, 12, 10), d(2025, 1, 31), "Dec 10–Jan 31 2025"},
		{d(2024, 3, 1), d(2025, 2, 28), "Mar 1–Feb 28 2025"},
		{d(2024, 3, 1), d(2025, 3, 1), "2024–2025"},
		{d(2023, 5, 1), d(2026, 1, 2), "2023–2026"},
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
// Muted is too faint for data at 10 px on dracula.
func TestStreakCardDetailUsesText(t *testing.T) {
	th, _ := theme.Lookup("alucard")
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

// streakBars renders the card and returns its chart bars and markup.
func streakBars(t *testing.T, days []github.DailyContribution, th theme.Theme) ([]svgRect, string) {
	t.Helper()
	data, err := streakCard{}.SVG(&github.Profile{DailyContributionsAllTime: days}, th)
	if err != nil {
		t.Fatal(err)
	}
	return parseRects(string(data))[1:], string(data)
}

// everyNth returns n days from start with a contribution on every step-th.
func everyNth(start time.Time, n, step int) []github.DailyContribution {
	counts := make([]int, n)
	for i := range counts {
		if i%step == 0 {
			counts[i] = 1
		}
	}
	return series(start, counts...)
}

// checkBinSums ties the chart to the headline numbers.
func checkBinSums(t *testing.T, bins []streakBin, s streakStats) {
	t.Helper()
	active, total := 0, 0
	for _, b := range bins {
		active += b.active
		total += b.days
	}
	if active != s.Active || total != s.Total {
		t.Errorf("bins sum to %d of %d days, the card says %d of %d", active, total, s.Active, s.Total)
	}
}

// TestStreakMonthBars checks one bar per calendar month from the first active
// day, as tall as its share of active days, with a gap for an idle month.
func TestStreakMonthBars(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	// 2026: nothing until 1 April; April 15 of 30 days, May none, June 1.
	days := series(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), make([]int, 181)...)
	for i := 90; i < 120; i += 2 {
		days[i].Count = 4
	}
	days[180].Count = 1
	stats := computeStreak(days)
	bins, months := streakBins(days, stats)
	if len(bins) != 3 || months != 1 {
		t.Fatalf("%d bins of %d months, want April to June", len(bins), months)
	}
	checkBinSums(t, bins, stats)

	bars, out := streakBars(t, days, th)
	// Three 24 px slots, centred, with the axis no longer than they are.
	if !strings.Contains(out, `<line x1="134.00" y1="164.5" x2="206.00" y2="164.5"`) {
		t.Errorf("the axis should span the three bins; got:\n%s", out)
	}
	if len(bars) != 2 {
		t.Fatalf("%d bars, want none for the idle month: %+v", len(bars), bars)
	}
	if b := bars[0]; b.x != 134 || b.w != 23 || b.h != 21 || b.y+b.h != 164 {
		t.Errorf("April = %+v, want 21 px tall on y=164 at x=134", b)
	}
	if b := bars[1]; b.x != 182 || b.h != 2 {
		t.Errorf("June = %+v, want the 2 px minimum in the third slot", b)
	}
}

// TestStreakBinsQuarterlyPast120Months switches to quarters only when months
// would be too thin, and keeps a long history inside the margins.
func TestStreakBinsQuarterlyPast120Months(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	start := time.Date(2007, 2, 10, 0, 0, 0, 0, time.UTC)
	daysTo := func(end time.Time) int { return int(end.Sub(start).Hours()/24) + 1 }
	cases := []struct {
		end          time.Time
		bins, months int
		caption      string
	}{
		{time.Date(2017, 1, 5, 0, 0, 0, 0, time.UTC), 120, 1, ">Days active per month · streaks highlighted<"},
		{time.Date(2017, 2, 5, 0, 0, 0, 0, time.UTC), 41, 3, ">Days active per quarter · streaks highlighted<"},
		{time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC), 76, 3, ">Days active per quarter · streaks highlighted<"},
	}
	for _, c := range cases {
		days := everyNth(start, daysTo(c.end), 3)
		stats := computeStreak(days)
		bins, months := streakBins(days, stats)
		if len(bins) != c.bins || months != c.months {
			t.Errorf("to %s: %d bins of %d months, want %d of %d", c.end.Format(time.DateOnly), len(bins), months, c.bins, c.months)
		}
		checkBinSums(t, bins, stats)
		bars, out := streakBars(t, days, th)
		for _, b := range bars {
			if b.x < 20 || b.x+b.w > 320 {
				t.Errorf("to %s: bar %+v leaves the margins", c.end.Format(time.DateOnly), b)
			}
		}
		if !strings.Contains(out, c.caption) {
			t.Errorf("to %s: missing %q", c.end.Format(time.DateOnly), c.caption)
		}
	}
}

// TestStreakYearLabels keeps the year labels apart and inside the margins,
// each naming the year of the bin it marks,
// and names the first month when no year fits.
func TestStreakYearLabels(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	for years := 1; years <= 25; years++ {
		days := everyNth(time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC), 365*years, 2)
		_, out := streakBars(t, days, th)
		bins, _ := streakBins(days, computeStreak(days))
		pitch := min(24, 300/float64(len(bins)))
		x0 := 170 - pitch*float64(len(bins))/2
		prev := -100.0
		labels := 0
		for _, m := range textBlock.FindAllStringSubmatch(out, -1) {
			if !strings.Contains(m[1], `y="176"`) {
				continue
			}
			labels++
			x, _ := strconv.ParseFloat(attrX.FindStringSubmatch(m[1])[1], 64)
			if x-prev < 28 {
				t.Errorf("%d years: label %s sits %.1f px from the previous one", years, m[2], x-prev)
			}
			if strings.Contains(m[1], "middle") {
				if x < 32 || x > 308 {
					t.Errorf("%d years: label %s at x=%.1f crosses the margin", years, m[2], x)
				}
				bin := bins[int(math.Round((x-x0)/pitch))].start
				if want := strconv.Itoa(bin.Year()); m[2] != want || bin.Month() != time.January {
					t.Errorf("%d years: label %s marks the bin of %s", years, m[2], bin.Format("Jan 2006"))
				}
			}
			prev = x
		}
		if labels == 0 {
			t.Errorf("%d years: no label under the axis", years)
		}
	}
	_, out := streakBars(t, series(time.Date(2026, 5, 3, 0, 0, 0, 0, time.UTC), 1, 1), th)
	if !strings.Contains(out, `<text x="158.00" y="176" font-size="10" fill="`+th.Muted+`">May 2026<`) {
		t.Errorf("a history without a January should name its first month; got:\n%s", out)
	}
}

// TestStreakHighlightsStreakMonths gives the full accent to exactly the
// months the longest and the current streak touch.
func TestStreakHighlightsStreakMonths(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	days := series(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), make([]int, 181)...) // to 30 June
	active := func(from, to int) {
		for i := from; i <= to; i++ {
			days[i].Count = 1
		}
	}
	active(0, 0)     // January: one day
	active(55, 62)   // 25 February to 4 March: the longest streak
	active(100, 101) // April
	active(130, 130) // May
	active(179, 180) // June: the current streak
	bars, _ := streakBars(t, days, th)
	dim := mixHex(th.Background, th.Accent, 0.55)
	want := []string{dim, th.Highlight, th.Highlight, dim, dim, th.Highlight}
	var got []string
	for _, b := range bars {
		got = append(got, b.fill)
	}
	if !slices.Equal(got, want) {
		t.Errorf("fills January to June = %v, want %v", got, want)
	}
}

// TestStreakNoDataKeepsHeroY leaves the numbers centred when there is nothing
// to chart, and moves them up when there is.
func TestStreakNoDataKeepsHeroY(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, days := range [][]github.DailyContribution{nil, series(start, 0, 0)} {
		bars, out := streakBars(t, days, th)
		if strings.Count(out, `y="100" font-size="28"`) != 3 || len(bars) != 0 || strings.Contains(out, "<line") || strings.Contains(out, "Days active") {
			t.Errorf("want three numbers at y=100 and no chart; got:\n%s", out)
		}
	}
	if _, out := streakBars(t, series(start, 1), th); strings.Count(out, `y="70" font-size="28"`) != 3 {
		t.Errorf("with a chart the numbers belong at y=70; got:\n%s", out)
	}
}
