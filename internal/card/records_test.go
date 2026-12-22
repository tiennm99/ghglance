package card

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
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
		">Records<",
		">Best day<", ">Apr 18, 2026<", ">88<",
		">Best month<", ">Apr 2026<",
		">Best week<", ">from Apr 12, 2026<",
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

// TestRecordsHeroesFitColumns keeps a huge record inside its third of the
// card: past 99,999 the number turns compact.
func TestRecordsHeroesFitColumns(t *testing.T) {
	var days []github.DailyContribution
	start := time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 7; i++ {
		days = append(days, github.DailyContribution{Date: start.AddDate(0, 0, i), Count: 300_000_000})
	}
	for _, h := range buildRecords(&github.Profile{DailyContributionsAllTime: days, WeekStart: time.Monday}) {
		if w := textWidth(h.value, fontHero); w > float64(cardW/3-8) {
			t.Errorf("%s: %q is %.0f px wide, past its column", h.label, h.value, w)
		}
	}
}

// recordBars returns the chart bars of one records column, left to right.
func recordBars(svg string, cx float64) []svgRect {
	var out []svgRect
	for _, r := range parseRects(svg)[1:] {
		if r.x >= cx-45 && r.x < cx+46 {
			out = append(out, r)
		}
	}
	return out
}

// TestRecordsWindow checks which periods stand beside the record: six on each
// side, shifted at either end of the history, and all of a short one.
func TestRecordsWindow(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	cases := []struct {
		name               string
		n, peak            int
		wantBars, wantSlot int
	}{
		{"first day", 40, 0, 13, 0},
		{"near the start", 40, 4, 13, 4},
		{"middle", 40, 20, 13, 6},
		{"last day", 40, 39, 13, 12},
		{"short history", 5, 3, 5, 3},
	}
	for _, c := range cases {
		counts := make([]int, c.n)
		for i := range counts {
			counts[i] = 10
		}
		counts[c.peak] = 40
		data, err := recordsCard{}.SVG(&github.Profile{DailyContributionsAllTime: series(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), counts...)}, th)
		if err != nil {
			t.Fatal(err)
		}
		bars := recordBars(string(data), 56)
		if len(bars) != c.wantBars {
			t.Fatalf("%s: %d bars, want %d", c.name, len(bars), c.wantBars)
		}
		for i, b := range bars {
			// 13 bars start at x=18; fewer stay centred under the number.
			if b.x != float64(56-(6*c.wantBars-1)/2+6*i) || b.w != 5 || b.y+b.h != 172 {
				t.Errorf("%s: bar %d = %+v, off its slot or baseline", c.name, i, b)
			}
			wantH, wantFill := 11.5, mixHex(th.Background, th.Accent, 0.40)
			if i == c.wantSlot {
				wantH, wantFill = 46, th.Highlight
			}
			if b.h != wantH || b.fill != wantFill {
				t.Errorf("%s: bar %d is %v px in %s, want %v in %s", c.name, i, b.h, b.fill, wantH, wantFill)
			}
		}
	}
}

// TestRecordsTypical pins the median of active periods, without a week or a
// month that is still running and without a figure from too few periods.
func TestRecordsTypical(t *testing.T) {
	counted := func(counts ...int) []period {
		var ps []period
		for _, n := range counts {
			ps = append(ps, period{Count: n})
		}
		return ps
	}
	if n, ok := typicalCount(counted(9, 0, 1, 5, 0, 3, 7, 100)); !ok || n != 5 {
		t.Errorf("median = %d, %v; want 5, the lower middle of 1 3 5 7 9 100", n, ok)
	}
	if _, ok := typicalCount(counted(1, 2, 3, 4, 0, 0)); ok {
		t.Error("four active periods should give no typical value")
	}

	// Monday 5 January to Tuesday 10 February 2026: five full weeks and an
	// unfinished one, January cut at its start, February unfinished.
	days := series(time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), make([]int, 37)...)
	weeks := weekPeriods(days, time.Monday)
	if len(weeks) != 6 || len(finishedPeriods(weeks, "week")) != 5 {
		t.Errorf("%d weeks, %d finished; want 6 and 5", len(weeks), len(finishedPeriods(weeks, "week")))
	}
	months := monthPeriods(days)
	if len(months) != 2 || len(finishedPeriods(months, "month")) != 1 {
		t.Errorf("%d months, %d finished; want 2 and 1", len(months), len(finishedPeriods(months, "month")))
	}
	if ps := dayPeriods(days); len(finishedPeriods(ps, "day")) != 37 {
		t.Error("the last day always counts")
	}
	if ps := monthPeriods(series(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), make([]int, 28)...)); len(finishedPeriods(ps, "month")) != 1 {
		t.Error("a month ending on its last day is finished")
	}

	for i := range days {
		days[i].Count = 2
	}
	th, _ := theme.Lookup("dracula")
	data, err := recordsCard{}.SVG(&github.Profile{DailyContributionsAllTime: days, WeekStart: time.Monday}, th)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<text x="56" y="188" font-size="10" fill="` + th.Text + `" text-anchor="middle">typical day 2<`, `<text x="169" y="188"`, ">typical week 14<"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in:\n%s", want, data)
		}
	}
	if strings.Contains(string(data), "typical month") {
		t.Error("one finished month should give no typical month")
	}
}

// TestRecordsCardUsesWeekStartAndFinishedPeriods renders five full weeks from
// Monday to Sunday and a running sixth, and checks the card itself: weeks cut
// at the configured day, a median without the running week, and a fainter bar
// for a day with nothing.
func TestRecordsCardUsesWeekStartAndFinishedPeriods(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	counts := make([]int, 5*7+3)
	for i := range counts {
		counts[i] = i/7 + 1
	}
	counts[30] = 0 // in the busiest week
	counts[35], counts[36], counts[37] = 1, 1, 1
	days := series(time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), counts...)
	out := renderCard(t, recordsCard{}, &github.Profile{DailyContributionsAllTime: days, WeekStart: time.Monday})

	weeks := recordBars(out, 169)
	want := weekPeriods(days, time.Monday)
	if len(weeks) != len(want) {
		t.Fatalf("%d week bars, want %d", len(weeks), len(want))
	}
	for i, w := range want { // 7 14 21 28 30 3, the record being 30
		if h := max(2, 46*float64(w.Count)/30); math.Abs(weeks[i].h-h) > 0.01 {
			t.Errorf("week %d is %.2f px tall, want %.2f for %d", i, weeks[i].h, h, w.Count)
		}
	}
	// Counting the running week would give 14.
	if !strings.Contains(out, ">typical week 21<") {
		t.Errorf("want a typical week of 21 in:\n%s", out)
	}

	// The record day is the first of the fifth week, index 28, so the chart
	// holds days 22 to 34 and the empty one is its ninth bar.
	dayBars := recordBars(out, 56)
	if len(dayBars) != 13 {
		t.Fatalf("%d day bars, want 13", len(dayBars))
	}
	for i, b := range dayBars {
		fill := mixHex(th.Background, th.Accent, 0.40)
		switch i {
		case 6:
			fill = th.Highlight
		case 8:
			fill = mixHex(th.Background, th.Accent, 0.15)
		}
		if b.fill != fill {
			t.Errorf("day bar %d in %s, want %s", i, b.fill, fill)
		}
	}
}

// TestRecordsNoDataKeepsHeroY leaves the dashes centred when there is nothing
// to chart.
func TestRecordsNoDataKeepsHeroY(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	for _, days := range [][]github.DailyContribution{nil, series(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 0, 0, 0)} {
		data, err := recordsCard{}.SVG(&github.Profile{DailyContributionsAllTime: days}, th)
		if err != nil {
			t.Fatal(err)
		}
		out := string(data)
		if strings.Count(out, `y="100" font-size="28"`) != 3 || len(parseRects(out)) != 1 || strings.Contains(out, "typical") {
			t.Errorf("want three dashes at y=100 and no chart; got:\n%s", out)
		}
	}
}

// TestPeriodsSkipPadding checks the shared bucketing: calendar starts,
// chronological order whatever the input order, padding days left out.
func TestPeriodsSkipPadding(t *testing.T) {
	days := []github.DailyContribution{{}, dayAt(2026, 2, 2, 3), dayAt(2026, 1, 31, 1), dayAt(2026, 2, 1, 2), {}}
	d := func(m time.Month, day int) time.Time { return time.Date(2026, m, day, 0, 0, 0, 0, time.UTC) }
	cases := []struct {
		name      string
		got, want []period
	}{
		{"days", dayPeriods(days), []period{{d(1, 31), 1, 1}, {d(2, 1), 2, 1}, {d(2, 2), 3, 1}}},
		{"weeks", weekPeriods(days, time.Monday), []period{{d(1, 26), 3, 2}, {d(2, 2), 3, 1}}},
		{"months", monthPeriods(days), []period{{d(1, 1), 1, 1}, {d(2, 1), 5, 2}}},
	}
	for _, c := range cases {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if i := peakIndex(cases[1].got); i != 0 {
		t.Errorf("tied weeks peak at %d, want the earliest", i)
	}
	if i := peakIndex([]period{{}, {}}); i != -1 {
		t.Errorf("peak of empty periods = %d, want -1", i)
	}
}
