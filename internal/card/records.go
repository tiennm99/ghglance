package card

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
)

type recordsCard struct{}

func (recordsCard) Filename() string { return "records.svg" }

// SVG renders the lifetime best day, week and month as headline numbers with
// their dates. Under each, the record stands among its neighbouring periods
// and the typical one is printed, so the number has something to compare to.
func (recordsCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	days := p.DailyContributionsAllTime
	charts := []struct {
		unit string
		ps   []period
	}{
		{"day", dayPeriods(days)},
		{"week", weekPeriods(days, p.WeekStart)},
		{"month", monthPeriods(days)},
	}

	var b strings.Builder
	b.WriteString(header(t, "Records", "all time"))
	// A day with a contribution puts one in its week and month too, so the
	// three columns have data together or not at all.
	if peakIndex(charts[0].ps) < 0 {
		writeHeroes(&b, buildRecords(p), heroY, t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}

	writeHeroes(&b, buildRecords(p), heroYTop, t)
	colW := cardW / len(charts)
	for i, c := range charts {
		cx := colW*i + colW/2
		writeRecordChart(&b, c.ps, cx, t)
		if n, ok := typicalCount(finishedPeriods(c.ps, c.unit)); ok {
			fmt.Fprintf(&b, `
  <text x="%d" y="188" font-size="%d" fill="%s" text-anchor="middle">typical %s %s</text>`,
				cx, fontNote, t.Text, c.unit, heroInt(n))
		}
	}
	b.WriteString(footer)
	return []byte(b.String()), nil
}

// recordSlots is how many periods a record chart shows: the record and up to
// 12 neighbours.
const recordSlots = 13

// recordWindow returns the bounds of the chart's periods: the record in the
// middle, shifted when it sits near either end of the n periods.
func recordWindow(peak, n int) (lo, hi int) {
	lo = min(max(0, peak-recordSlots/2), max(0, n-recordSlots))
	return lo, min(n, lo+recordSlots)
}

// writeRecordChart draws the periods around the record as bars centred on cx,
// scaled to the record. ps must hold a contribution.
func writeRecordChart(b *strings.Builder, ps []period, cx int, t theme.Theme) {
	const (
		baseY   = 172
		barH    = 46.0
		minBarH = 2.0
		barW    = 5
		pitch   = 6
	)
	near := mixHex(t.Background, t.Accent, 0.40)
	empty := mixHex(t.Background, t.Accent, 0.15)
	peak := peakIndex(ps)
	lo, hi := recordWindow(peak, len(ps))
	x0 := cx - (pitch*(hi-lo)-1)/2 // whole pixels keep the bars sharp
	for i := lo; i < hi; i++ {
		h := math.Max(minBarH, barH*float64(ps[i].Count)/float64(ps[peak].Count))
		fill := near
		switch {
		case i == peak:
			fill = t.Highlight
		case ps[i].Count == 0:
			fill = empty
		}
		fmt.Fprintf(b, `
  <rect x="%d" y="%.2f" width="%d" height="%.2f" rx="1" fill="%s"/>`,
			x0+pitch*(i-lo), baseY-h, barW, h, fill)
	}
}

// finishedPeriods drops the last week or month while it is still running: a
// partial total would pull the typical value down.
func finishedPeriods(ps []period, unit string) []period {
	if len(ps) == 0 {
		return ps
	}
	last := ps[len(ps)-1]
	full := 1
	switch unit {
	case "week":
		full = 7
	case "month":
		full = last.Start.AddDate(0, 1, -1).Day()
	}
	if last.Days < full {
		return ps[:len(ps)-1]
	}
	return ps
}

// typicalCount is the median of the periods with a contribution, the lower
// one of an even number. Fewer than 5 say nothing about what is typical.
func typicalCount(ps []period) (n int, ok bool) {
	var counts []int
	for _, p := range ps {
		if p.Count > 0 {
			counts = append(counts, p.Count)
		}
	}
	if len(counts) < 5 {
		return 0, false
	}
	sort.Ints(counts)
	return counts[(len(counts)-1)/2], true
}

// buildRecords returns the best day, week and month with their dates; with
// no contributions each shows a dash.
func buildRecords(p *github.Profile) []hero {
	const dash = "—"
	days := p.DailyContributionsAllTime

	day := hero{value: dash, label: "Best day"}
	if n, d := peakDay(days); !d.IsZero() {
		day.value, day.detail = heroInt(n), d.Format("Jan 2, 2006")
	}
	week := hero{value: dash, label: "Best week"}
	if n, d := peakWeek(days, p.WeekStart); !d.IsZero() {
		week.value, week.detail = heroInt(n), "from "+d.Format("Jan 2, 2006")
	}
	month := hero{value: dash, label: "Best month"}
	if n, d := peakMonth(days); !d.IsZero() {
		month.value, month.detail = heroInt(n), d.Format("Jan 2006")
	}
	return []hero{day, week, month}
}

// peakDay returns the highest single-day count and its date, the earliest on
// a tie.
func peakDay(days []github.DailyContribution) (int, time.Time) {
	return peakPeriod(dayPeriods(days))
}

// peakWeek returns the total and first day of the busiest calendar week
// starting on weekStart, the earliest on a tie.
func peakWeek(days []github.DailyContribution, weekStart time.Weekday) (int, time.Time) {
	return peakPeriod(weekPeriods(days, weekStart))
}

// peakMonth returns the total and first day of the busiest calendar month,
// the earliest on a tie.
func peakMonth(days []github.DailyContribution) (int, time.Time) {
	return peakPeriod(monthPeriods(days))
}

func peakPeriod(ps []period) (int, time.Time) {
	i := peakIndex(ps)
	if i < 0 {
		return 0, time.Time{}
	}
	return ps[i].Count, ps[i].Start
}
