package card

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/tiennm99/ghglance/v3/internal/github"
	"github.com/tiennm99/ghglance/v3/internal/theme"
)

type contributionsByYearCard struct{}

func (contributionsByYearCard) Filename() string { return "contributions-by-year.svg" }

func (contributionsByYearCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	const (
		width    = cardW
		leftPad  = cardInset
		rightPad = cardInset
		topPad   = 54 // leaves room for the peak's label under the title
		chartH   = 100
		barGap   = 2
	)

	buckets := aggregateByYear(p.DailyContributionsAllTime)

	var b strings.Builder
	note := ""
	if len(buckets) > 0 {
		note = fmt.Sprintf("since %d", buckets[0].Year)
	}
	b.WriteString(header(t, "Contributions by Year", note))

	if len(buckets) == 0 {
		writeEmpty(&b, "No contribution data available.", t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}

	chartW := width - leftPad - rightPad
	barW := float64(chartW-barGap*(len(buckets)-1)) / float64(len(buckets))

	var maxVal int
	peakIdx := 0
	for i, bk := range buckets {
		if bk.Count > maxVal {
			maxVal = bk.Count
			peakIdx = i
		}
	}
	// No Y axis: every bar prints its own value, so bars scale against the
	// tallest one and the chart takes the width an axis gutter would use.
	yMax := float64(max(maxVal, 1))

	// X axis baseline.
	fmt.Fprintf(&b, `
  <line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s"/>`,
		leftPad, topPad+chartH, leftPad+chartW, topPad+chartH, t.Muted)

	// Bars + year labels. Peak year uses Accent; others use a muted Accent
	// mix so the eye snaps to the year that matters most.
	dim := mixHex(t.Background, t.Accent, 0.55)
	for i, bk := range buckets {
		barH := float64(chartH) * float64(bk.Count) / yMax
		if bk.Count > 0 {
			// A tiny year beside a huge peak would draw a sub-pixel bar that
			// merges with the baseline.
			barH = math.Max(barH, minYearBarH)
		}
		x := float64(leftPad) + (barW+float64(barGap))*float64(i)
		y := float64(topPad+chartH) - barH
		fill := dim
		if i == peakIdx {
			fill = t.Accent
		}
		fmt.Fprintf(&b, `
  <rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="2" fill="%s"><title>%d — %d contributions</title></rect>`,
			x, y, barW, barH, fill, bk.Year, bk.Count)

		if v := compactInt(bk.Count); bk.Count > 0 && float64(len(v))*float64(fontNote)*0.6 <= barW+float64(barGap) {
			fmt.Fprintf(&b, `
  <text x="%.2f" y="%.2f" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
				x+barW/2, y-3, fontNote, t.Text, v)
		}

		if yearLabelVisible(i, len(buckets), barW+float64(barGap)) {
			cx := x + barW/2
			fmt.Fprintf(&b, `
  <text x="%.2f" y="%d" font-size="%d" fill="%s" text-anchor="middle">%d</text>`,
				cx, topPad+chartH+14, fontNote, t.Muted, bk.Year)
		}
	}

	b.WriteString(footer)
	return []byte(b.String()), nil
}

// minYearBarH is the shortest bar a year with any contribution gets.
const minYearBarH = 2.0

// yearBucket holds a calendar-year aggregate count.
type yearBucket struct {
	Year  int
	Count int
}

// aggregateByYear bins the daily series into year totals, ascending. Missing
// years between first and last (rare but possible) become zero rows so the
// x-axis stays chronologically continuous.
func aggregateByYear(days []github.DailyContribution) []yearBucket {
	if len(days) == 0 {
		return nil
	}
	counts := map[int]int{}
	var minY, maxY int
	minY, maxY = days[0].Date.Year(), days[0].Date.Year()
	for _, d := range days {
		y := d.Date.Year()
		counts[y] += d.Count
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}
	out := make([]yearBucket, 0, maxY-minY+1)
	for y := minY; y <= maxY; y++ {
		out = append(out, yearBucket{Year: y, Count: counts[y]})
	}
	// Defensive sort in case caller ever passes an unordered slice.
	sort.Slice(out, func(i, j int) bool { return out[i].Year < out[j].Year })
	return out
}

// minYearLabelPitch is the closest two year labels may sit, center to
// center: a four-digit year at the axis font is about 24 px wide.
const minYearLabelPitch = 28

// yearLabelVisible reports whether bar i of n, spaced pitch px apart, gets a
// year label. Labels follow yearLabelStride and the last year is always
// labelled; a stride label that would sit closer than minYearLabelPitch to
// that pinned last label is dropped so the two never overlap.
func yearLabelVisible(i, n int, pitch float64) bool {
	if i == n-1 {
		return true
	}
	if i%yearLabelStride(n) != 0 {
		return false
	}
	return float64(n-1-i)*pitch >= minYearLabelPitch
}

// yearLabelStride picks how many years between printed x-axis labels so the
// axis stays legible when the user has a long GitHub history.
func yearLabelStride(n int) int {
	switch {
	case n <= 8:
		return 1
	case n <= 16:
		return 2
	default:
		return 3
	}
}

// compactInt shortens large counts for bar labels: 950, 8.4k, 12k, 1.2M.
// Every branch rounds rather than truncates.
func compactInt(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d", n)
	case n < 10_000:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1000), ".0") + "k"
	case n < 999_500:
		// Round to the nearest thousand; 999,500 and up would print "1000k",
		// so the bound hands them to the M branch instead.
		return fmt.Sprintf("%dk", (n+500)/1000)
	default:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1_000_000), ".0") + "M"
	}
}
