package card

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
)

type streakCard struct{}

func (streakCard) Filename() string { return "streak.svg" }

// Headline-number baselines: heroY when they are the whole body, heroYTop
// when a chart or a list sits under them.
const (
	heroY    = 100
	heroYTop = 70
)

// SVG renders the current and longest streaks and the active days as
// headline numbers, each with its dates or share underneath, over a bar per
// month showing the share of its days that were active.
func (streakCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	stats := computeStreak(p.DailyContributionsAllTime)
	var refYear int
	if n := len(p.DailyContributionsAllTime); n > 0 {
		refYear = p.DailyContributionsAllTime[n-1].Date.Year()
	}

	var b strings.Builder
	b.WriteString(header(t, "Streak", "all time"))
	y := heroY
	if stats.Active > 0 {
		y = heroYTop
	}
	writeHeroes(&b, []hero{
		{heroInt(stats.Current), "Current streak", streakRange(stats.CurrentStart, stats.CurrentEnd, refYear)},
		{heroInt(stats.Longest), "Longest streak", streakRange(stats.LongestStart, stats.LongestEnd, refYear)},
		{heroInt(stats.Active), "Active days", activeDaysDetail(stats.Active, stats.Total)},
	}, y, t)
	if stats.Active > 0 {
		writeStreakBars(&b, p.DailyContributionsAllTime, stats, t)
	}
	b.WriteString(footer)
	return []byte(b.String()), nil
}

// streakBin is one bar of the streak chart: a calendar month, or a calendar
// quarter on a long history.
type streakBin struct {
	start     time.Time
	active    int // days with a contribution
	days      int // days in the series, from the first active day on
	highlight bool
}

// maxStreakMonths is the longest history drawn by month; past it a bar would
// be too thin to see, so the bins become quarters.
const maxStreakMonths = 120

// streakBins splits the series, from the first active day to its end, into
// consecutive months or quarters, months being the bin length. The bins cover
// exactly the days computeStreak counts, so they sum to its Active and Total.
func streakBins(days []github.DailyContribution, stats streakStats) (bins []streakBin, months int) {
	first := 0
	for first < len(days) && days[first].Count == 0 {
		first++
	}
	days = days[first:]
	if len(days) == 0 {
		return nil, 1
	}

	monthOf := func(d time.Time) int { return d.Year()*12 + int(d.Month()) - 1 }
	m0, m1 := monthOf(days[0].Date), monthOf(days[len(days)-1].Date)
	months = 1
	if m1-m0+1 > maxStreakMonths {
		months = 3
	}
	bin0 := m0 / months
	bins = make([]streakBin, m1/months-bin0+1)
	for i := range bins {
		bins[i].start = time.Date(0, time.Month((bin0+i)*months+1), 1, 0, 0, 0, 0, time.UTC)
		end := bins[i].start.AddDate(0, months, 0)
		overlaps := func(from, to time.Time) bool {
			return !from.IsZero() && from.Before(end) && !to.Before(bins[i].start)
		}
		bins[i].highlight = overlaps(stats.LongestStart, stats.LongestEnd) ||
			overlaps(stats.CurrentStart, stats.CurrentEnd)
	}
	for _, d := range days {
		bin := &bins[monthOf(d.Date)/months-bin0]
		bin.days++
		if d.Count > 0 {
			bin.active++
		}
	}
	return bins, months
}

// writeStreakBars draws one bar per bin, its height the share of active days,
// with the bins of the longest and the current streak in the highlight.
func writeStreakBars(b *strings.Builder, days []github.DailyContribution, stats streakStats, t theme.Theme) {
	const (
		baseY    = 164
		barH     = 42.0 // every day active
		minBarH  = 2.0
		maxPitch = 24.0
		chartW   = cardW - 2*cardInset
		labelY   = 176
	)
	bins, months := streakBins(days, stats)
	pitch := math.Min(maxPitch, chartW/float64(len(bins)))
	// A short history is centred: bars at one end of an empty axis would read
	// as missing data.
	width := pitch * float64(len(bins))
	x0 := cardInset + (chartW-width)/2
	gap := 0.5
	if pitch >= 4 {
		gap = 1
	}

	dim := mixHex(t.Background, t.Accent, 0.55)
	for i, bin := range bins {
		if bin.active == 0 {
			continue
		}
		h := math.Max(minBarH, barH*float64(bin.active)/float64(bin.days))
		fill := dim
		if bin.highlight {
			fill = t.Highlight
		}
		fmt.Fprintf(b, `
  <rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="%s"/>`,
			x0+pitch*float64(i), baseY-h, pitch-gap, h, fill)
	}
	fmt.Fprintf(b, `
  <line x1="%.2f" y1="%.1f" x2="%.2f" y2="%.1f" stroke="%s"/>`,
		x0, baseY+0.5, x0+width, baseY+0.5, t.Muted)

	labelled := false
	for _, i := range streakYearLabels(bins, months, x0, pitch) {
		labelled = true
		fmt.Fprintf(b, `
  <text x="%.2f" y="%d" font-size="%d" fill="%s" text-anchor="middle">%d</text>`,
			x0+pitch*float64(i), labelY, fontNote, t.Muted, bins[i].start.Year())
	}
	if !labelled {
		fmt.Fprintf(b, `
  <text x="%.2f" y="%d" font-size="%d" fill="%s">%s</text>`,
			x0, labelY, fontNote, t.Muted, bins[0].start.Format("Jan 2006"))
	}

	unit := "month"
	if months == 3 {
		unit = "quarter"
	}
	fmt.Fprintf(b, `
  <text x="%d" y="190" font-size="%d" fill="%s" text-anchor="middle">Days active per %s · streaks highlighted</text>`,
		cardW/2, fontNote, t.Text, unit)
}

// streakYearLabels returns the bins opening a year that get a label at their
// left edge: every one, or every 2, 3 or 5 years back from the last so that
// labels never touch. The first bin starts at x0. A label that would cross the card's margins is left out.
func streakYearLabels(bins []streakBin, months int, x0, pitch float64) []int {
	const minPitch = 28 // a four-digit year at the note font is 24 px wide
	yearW := pitch * 12 / float64(months)
	stride := 5
	for _, s := range []int{1, 2, 3} {
		if yearW*float64(s) >= minPitch {
			stride = s
			break
		}
	}
	var out []int
	lastYear := bins[len(bins)-1].start.Year()
	for i, bin := range bins {
		x := x0 + pitch*float64(i)
		if bin.start.Month() == time.January && (lastYear-bin.start.Year())%stride == 0 && x >= 32 && x <= 308 {
			out = append(out, i)
		}
	}
	return out
}

// streakStats is the post-processed daily series summarised for the card.
type streakStats struct {
	Current                  int
	CurrentStart, CurrentEnd time.Time
	Longest                  int
	LongestStart, LongestEnd time.Time
	Active                   int // days with ≥1 contribution
	Total                    int // days from the first active day to the end
}

// computeStreak walks the daily series once. Total counts from the first
// active day, not the start of the series: the all-time series opens on
// 1 January of the first contribution year, so days before the first
// contribution (often before the account existed) would pad the denominator.
// The "current streak" runs
// backwards from the most recent day; if today has 0 contributions we still
// count yesterday as current (a single-day grace) so the card doesn't reset
// the moment a user hasn't pushed yet today.
func computeStreak(days []github.DailyContribution) streakStats {
	var s streakStats
	if len(days) == 0 {
		return s
	}
	// Longest streak + active day count: single forward pass.
	var run int
	var runStart time.Time
	for i, d := range days {
		if d.Count > 0 {
			if s.Active == 0 {
				s.Total = len(days) - i
			}
			s.Active++
			if run == 0 {
				runStart = d.Date
			}
			run++
			if run > s.Longest {
				s.Longest = run
				s.LongestStart = runStart
				s.LongestEnd = d.Date
			}
		} else {
			run = 0
		}
	}

	// Current streak: walk backwards from the end. Skip at most one trailing
	// zero-day (today-not-pushed-yet) before aborting.
	tail := len(days) - 1
	if days[tail].Count == 0 && tail > 0 {
		tail--
	}
	for i := tail; i >= 0; i-- {
		if days[i].Count == 0 {
			break
		}
		s.Current++
		s.CurrentEnd = days[tail].Date
		s.CurrentStart = days[i].Date
	}
	return s
}

// activeDaysDetail renders the "/ total" denominator as a small sub-line so
// the big number in the column stays a single formatted integer — that way
// a user with 10,000+ active days never squeezes against the column edges.
func activeDaysDetail(active, total int) string {
	if total <= 0 {
		return ""
	}
	pct := (100*active + total/2) / total
	return fmt.Sprintf("of %s (%d%%)", formatInt(total), pct)
}

// streakRange formats the open/close dates of a streak for the small detail
// line. Each column is ~113 px wide at font-size 10 (≤ 18 chars), so the
// en dash takes no spaces and the year appears only once, and only when the
// streak ends in a year other than refYear (the series' last year). A streak
// of a year or more names its years instead of its days.
//
//	same day          -> "Jan 2 2025"
//	refYear           -> "Jan 2–Dec 31"
//	other single year -> "Mar 30–Sep 21 2025"
//	across New Year   -> "Dec 30–Jan 2", "Dec 30–Jan 2 2025"
//	a year or more    -> "2024–2026"
func streakRange(start, end time.Time, refYear int) string {
	if start.IsZero() || end.IsZero() {
		return ""
	}
	if start.Equal(end) {
		return start.Format("Jan 2 2006")
	}
	if !end.Before(start.AddDate(1, 0, 0)) {
		return fmt.Sprintf("%d–%d", start.Year(), end.Year())
	}
	r := start.Format("Jan 2") + "–" + end.Format("Jan 2")
	if end.Year() != refYear {
		r += end.Format(" 2006")
	}
	return r
}
