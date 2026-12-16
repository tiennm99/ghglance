package card

import (
	"strings"
	"time"

	"github.com/tiennm99/ghglance/v3/internal/github"
	"github.com/tiennm99/ghglance/v3/internal/theme"
)

type recordsCard struct{}

func (recordsCard) Filename() string { return "records.svg" }

// SVG renders the lifetime best day, week and month as headline numbers,
// laid out like the streak card, with each record's date underneath.
func (recordsCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	var b strings.Builder
	b.WriteString(header(t, "Records", "all time"))
	writeHeroes(&b, buildRecords(p), heroY, t)
	b.WriteString(footer)
	return []byte(b.String()), nil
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
