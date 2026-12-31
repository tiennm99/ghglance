package card

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
)

type contributionsByYearCard struct{}

func (contributionsByYearCard) Filename() string { return "contributions-by-year.svg" }

// SVG renders a year by month grid, one row per year, with a bar and the
// printed total at the end of each row. The shades split at the quartiles of
// the month totals, so one very busy year does not flatten the others.
func (contributionsByYearCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	const (
		gridTop    = 58 // top of the area the rows are centred in
		gridH      = 130
		cellX0     = 53
		cellPitch  = 14
		cellW      = 13
		barX       = 228
		barW       = 54
		minYearBar = 2.0 // shortest bar a year with any contribution gets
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

	n := len(buckets)
	h := byYearRowPitch(n)
	top := gridTop + (gridH-float64(n)*h)/2
	rowY := func(r int) float64 { return top + float64(r)*h }

	for i, m := range "JFMAMJJASOND" {
		fmt.Fprintf(&b, `
  <text x="%.1f" y="%.2f" font-size="%d" fill="%s" text-anchor="middle">%c</text>`,
			cellX0+cellW/2.0+float64(cellPitch*i), top-4, fontNote, t.Muted, m)
	}

	// Only months present in the series get a cell, so the current year stops
	// at the current month.
	months := monthPeriods(p.DailyContributionsAllTime)
	counts := make([]int, len(months))
	for i, m := range months {
		counts[i] = m.Count
	}
	limits := quartileLimitsInts(counts)
	ramp := heatmapRamp(t)
	for _, m := range months {
		fmt.Fprintf(&b, `
  <rect x="%d" y="%.2f" width="%d" height="%.2f" rx="%.2f" fill="%s"><title>%s — %d</title></rect>`,
			cellX0+cellPitch*(int(m.Start.Month())-1), rowY(m.Start.Year()-buckets[0].Year),
			cellW, h-1, math.Min(1.5, (h-1)/2), ramp[bucketFor(m.Count, limits)],
			m.Start.Format("2006-01"), m.Count)
	}

	peakIdx, peak := -1, 0
	for i, bk := range buckets {
		if bk.Count > peak {
			peakIdx, peak = i, bk.Count
		}
	}
	dim := mixHex(t.Background, t.Accent, 0.55)
	barH := math.Max(2, math.Round(0.6*h)-1)
	labelled := byYearLabels(n, peakIdx, h)
	for i, bk := range buckets {
		mid := rowY(i) + (h-1)/2
		barY := mid - barH/2
		fmt.Fprintf(&b, `
  <g><title>%d — %d contributions</title>
  <rect x="%d" y="%.2f" width="%d" height="%.0f" rx="%.1f" fill="%s" fill-opacity="0.15"/>`,
			bk.Year, bk.Count, barX, barY, barW, barH, math.Min(2, barH/2), t.Accent)
		fill, weight := dim, ""
		if i == peakIdx {
			fill, weight = t.Highlight, ` font-weight="600"`
		}
		if bk.Count > 0 {
			fmt.Fprintf(&b, `
  <rect x="%d" y="%.2f" width="%.2f" height="%.0f" rx="%.1f" fill="%s"/>`,
				barX, barY, math.Max(minYearBar, barW*float64(bk.Count)/float64(peak)), barH, math.Min(2, barH/2), fill)
		}
		b.WriteString(`</g>`)

		if !labelled[i] {
			continue
		}
		fmt.Fprintf(&b, `
  <text x="%d" y="%.2f" font-size="%d" fill="%s">%d</text>
  <text x="%d" y="%.2f" font-size="%d"%s fill="%s" text-anchor="end">%s</text>`,
			cardInset, mid+3.5, fontNote, t.Muted, bk.Year,
			cardW-cardInset, mid+3.5, fontNote, weight, t.Text, compactInt(bk.Count))
	}

	b.WriteString(footer)
	return []byte(b.String()), nil
}

// byYearRowPitch is the height of one of n year rows: they share the grid's
// 130 px, up to a limit that keeps short histories from stretching.
func byYearRowPitch(n int) float64 {
	limit := 16.0
	if n <= 4 {
		limit = 26
	}
	return math.Min(limit, 130/float64(n))
}

// byYearLabels reports which of n rows, h px tall, print their year and
// total. Every row does while they are tall enough for the note font, then
// every second, third or as many as the font needs, counted back from the
// last year so it always shows.
// The peak year, the one highlighted bar, prints too and takes the place of
// the labels it would touch, unless the last year's is one of them.
func byYearLabels(n, peak int, h float64) []bool {
	const minGap = 10 // px between baselines at the note font
	stride := max(3, int(math.Ceil(minGap/h)))
	switch {
	case h >= 11:
		stride = 1
	case h >= 5.5:
		stride = 2
	}
	out := make([]bool, n)
	for r := range out {
		out[r] = (n-1-r)%stride == 0
	}
	touchesPeak := func(r int) bool { return math.Abs(float64(r-peak))*h < minGap }
	if peak < 0 || out[peak] || touchesPeak(n-1) {
		return out
	}
	for r := range out {
		out[r] = r == peak || out[r] && !touchesPeak(r)
	}
	return out
}

// yearBucket holds a calendar-year aggregate count.
type yearBucket struct {
	Year  int
	Count int
}

// aggregateByYear bins the daily series into year totals, ascending. Missing
// years between first and last (rare but possible) become zero rows so the
// years stay continuous.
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

// compactInt shortens large counts: 950, 8.4k, 12k, 1.2M.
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
