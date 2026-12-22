package card

import (
	"sort"
	"time"

	"github.com/tiennm99/ghglance/v4/internal/github"
)

// period is one day, calendar week or calendar month of the daily series.
type period struct {
	Start time.Time
	Count int
	Days  int // days of the period present in the series
}

// dayPeriods returns one period per day.
func dayPeriods(days []github.DailyContribution) []period {
	return groupPeriods(days, func(d time.Time) time.Time { return d })
}

// weekPeriods returns one period per calendar week starting on weekStart.
func weekPeriods(days []github.DailyContribution, weekStart time.Weekday) []period {
	return groupPeriods(days, func(d time.Time) time.Time {
		return d.AddDate(0, 0, -((int(d.Weekday()) - int(weekStart) + 7) % 7))
	})
}

// monthPeriods returns one period per calendar month.
func monthPeriods(days []github.DailyContribution) []period {
	return groupPeriods(days, monthStart)
}

func monthStart(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// groupPeriods sums days that share a start, in chronological order. Days
// with a zero date are grid padding and are skipped.
func groupPeriods(days []github.DailyContribution, start func(time.Time) time.Time) []period {
	var out []period
	index := map[time.Time]int{}
	for _, d := range days {
		if d.Date.IsZero() {
			continue
		}
		s := start(d.Date)
		i, ok := index[s]
		if !ok {
			i = len(out)
			index[s] = i
			out = append(out, period{Start: s})
		}
		out[i].Count += d.Count
		out[i].Days++
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out
}

// peakIndex returns the index of the largest period, the earliest on a tie,
// or -1 when no period has a contribution.
func peakIndex(ps []period) int {
	best, bestCount := -1, 0
	for i, p := range ps {
		if p.Count > bestCount {
			best, bestCount = i, p.Count
		}
	}
	return best
}
