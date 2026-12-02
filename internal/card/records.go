package card

import (
	"fmt"
	"strings"
	"time"

	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
)

type recordsCard struct{}

func (recordsCard) Filename() string { return "records.svg" }

// SVG renders three lifetime "personal-best" records (best day, week and
// month) in the stats card's row style. Peaks that other cards already show
// (the busiest year on by-year, the join date on profile-details) stay off.
// With only three rows, they are spread evenly over the body instead of
// packed under the title.
func (recordsCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	const (
		width    = 340
		height   = 200
		rowX     = 20
		rowY0    = 78
		rowDY    = 40
		iconSize = 12
		valueX   = 320
	)

	rows := buildRecordRows(p)

	var b strings.Builder
	b.WriteString(header(width, height, t.Background, t.Stroke, t.StrokeOpacity, t.Title, "Records (all time)"))

	scale := float64(iconSize) / 16.0
	for i, r := range rows {
		y := rowY0 + i*rowDY
		fmt.Fprintf(&b, `
  <g transform="translate(%d,%.2f) scale(%.3f)" fill="%s">%s</g>
  <text x="%d" y="%d" font-size="%d" fill="%s">%s</text>
  <text x="%d" y="%d" font-size="%d" font-weight="600" fill="%s" text-anchor="end">%s</text>`,
			rowX, float64(y-iconSize+2), scale, t.Muted, r.icon,
			rowX+iconSize+8, y, fontBody, t.Text, escapeXML(r.label),
			valueX, y, fontBody, t.Accent, escapeXML(r.value))
	}

	b.WriteString(footer)
	return []byte(b.String()), nil
}

// recordRow mirrors statRow — icon + label + accent value rendered right-aligned.
type recordRow struct {
	icon  string
	label string
	value string
}

// buildRecordRows derives the three record values from the Profile. Empty
// data yields an em-dash placeholder so the card always renders three rows.
func buildRecordRows(p *github.Profile) []recordRow {
	const dash = "—"
	days := p.DailyContributionsAllTime

	bestDayValue := dash
	if n, d := peakDay(days); !d.IsZero() {
		bestDayValue = fmt.Sprintf("%s on %s", formatInt(n), d.Format("2006-01-02"))
	}

	bestWeekValue := dash
	if n, d := peakWeek(days, p.WeekStart); !d.IsZero() {
		bestWeekValue = fmt.Sprintf("%s, week of %s", formatInt(n), d.Format("2006-01-02"))
	}

	bestMonthValue := dash
	if n, d := peakMonth(days); !d.IsZero() {
		bestMonthValue = fmt.Sprintf("%s in %s", formatInt(n), d.Format("Jan 2006"))
	}

	return []recordRow{
		{iconCommit, "Best day", bestDayValue},
		{iconHistory, "Best week", bestWeekValue},
		{iconCalendar, "Best month", bestMonthValue},
	}
}

// peakDay returns the highest single-day count and its date. Ties resolve to
// the earliest date because the loop only overwrites on strictly-greater
// counts and the input is chronological.
func peakDay(days []github.DailyContribution) (int, time.Time) {
	var maxCount int
	var maxDate time.Time
	for _, d := range days {
		if d.Date.IsZero() {
			continue
		}
		if d.Count > maxCount {
			maxCount = d.Count
			maxDate = d.Date
		}
	}
	return maxCount, maxDate
}

// peakMonth aggregates contributions by calendar month and returns the
// busiest month's total + the first-of-month date for that bucket. Ties
// resolve to the earliest month — `firstSeen` records the input index where
// each bucket was opened so we don't depend on Go map iteration order.
func peakMonth(days []github.DailyContribution) (int, time.Time) {
	if len(days) == 0 {
		return 0, time.Time{}
	}
	type monthKey struct {
		year  int
		month time.Month
	}
	totals := make(map[monthKey]int)
	firstSeen := make(map[monthKey]int)
	for i, d := range days {
		if d.Date.IsZero() {
			continue
		}
		k := monthKey{d.Date.Year(), d.Date.Month()}
		if _, ok := totals[k]; !ok {
			firstSeen[k] = i
		}
		totals[k] += d.Count
	}
	var bestKey monthKey
	bestCount := 0
	bestSeen := -1
	for k, c := range totals {
		if c > bestCount || (c == bestCount && (bestSeen < 0 || firstSeen[k] < bestSeen)) {
			bestCount = c
			bestKey = k
			bestSeen = firstSeen[k]
		}
	}
	if bestCount == 0 {
		return 0, time.Time{}
	}
	return bestCount, time.Date(bestKey.year, bestKey.month, 1, 0, 0, 0, 0, time.UTC)
}

// peakWeek sums contributions per calendar week starting on weekStart and
// returns the busiest week's total and first day. Ties resolve to the
// earliest week.
func peakWeek(days []github.DailyContribution, weekStart time.Weekday) (int, time.Time) {
	totals := map[time.Time]int{}
	var order []time.Time
	for _, d := range days {
		if d.Date.IsZero() {
			continue
		}
		start := d.Date.AddDate(0, 0, -((int(d.Date.Weekday()) - int(weekStart) + 7) % 7))
		if _, ok := totals[start]; !ok {
			order = append(order, start)
		}
		totals[start] += d.Count
	}
	best, bestStart := 0, time.Time{}
	for _, s := range order {
		if totals[s] > best {
			best, bestStart = totals[s], s
		}
	}
	return best, bestStart
}
