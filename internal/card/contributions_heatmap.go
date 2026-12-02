package card

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
)

type contributionsHeatmapCard struct{}

func (contributionsHeatmapCard) Filename() string { return "contributions-heatmap.svg" }

func (contributionsHeatmapCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	return renderHeatmap("Contributions (last year)", p.DailyContributions, p.WeekStart, t), nil
}

// renderHeatmap draws the 53-week contribution calendar as two stacked
// halves of ~27 weeks each. A single-row version has to shrink cells to
// 4×4 to fit 53 weeks inside the 340 px width; splitting the year into two
// halves lets each half be 27 weeks wide at 8×8 cells — 4× the cell area
// and distinctly more readable, while the year still reads top-to-bottom
// left-to-right. Cell color mixes theme.Background with theme.Accent in
// four intensity buckets split at the quartiles of the active days, as
// GitHub's own calendar does, so every palette inherits a usable heatmap and
// one outlier day cannot wash the rest of the year into the lowest shade.
// weekStart controls which weekday sits on row 0 (default time.Sunday).
func renderHeatmap(title string, days []github.DailyContribution, weekStart time.Weekday, t theme.Theme) []byte {
	const (
		width    = 340
		height   = 200
		cellSize = 8
		cellGap  = 1
		leftPad  = 30
		topPadA  = 52 // top half origin; month labels at topPadA - 4 clear the title
		halfGap  = 13 // vertical space between the two halves
	)
	halfH := 7*(cellSize+cellGap) - cellGap // 7 rows of cells occupy this many px
	topPadB := topPadA + halfH + halfGap

	var b strings.Builder
	b.WriteString(header(width, height, t.Background, t.Stroke, t.StrokeOpacity, t.Title, title))

	if len(days) == 0 {
		writeEmpty(&b, "No contribution data available.", t)
		b.WriteString(footer)
		return []byte(b.String())
	}

	cells := padToWeekGrid(days, weekStart)
	weeks := len(cells) / 7

	limits := quartileLimits(cells)
	ramp := heatmapRamp(t)

	// Split the year at the week boundary nearest the middle — the top half
	// gets the ceiling so the first half holds ≥ the second when weeks is odd.
	mid := (weeks + 1) / 2
	halves := [2]struct {
		startWeek int
		endWeek   int
		topPad    int
	}{
		{0, mid, topPadA},
		{mid, weeks, topPadB},
	}

	for _, h := range halves {
		renderHeatmapHalf(&b, cells, h.startWeek, h.endWeek, h.topPad, leftPad, cellSize, cellGap, ramp, limits, weekStart, t)
	}
	writeHeatmapTotal(&b, days, topPadA+halfH, t)

	b.WriteString(footer)
	return []byte(b.String())
}

// renderHeatmapHalf draws one half of the heatmap: weekday labels on the
// left, month labels above, and the 7×(endWeek-startWeek) grid itself.
// Labels are printed on odd rows (1, 3, 5) so the 3-per-column cadence
// matches GitHub's own calendar regardless of which weekday starts the week.
func renderHeatmapHalf(b *strings.Builder, cells []github.DailyContribution, startWeek, endWeek, topPad, leftPad, cellSize, cellGap int, ramp [5]string, limits [3]int, weekStart time.Weekday, t theme.Theme) {
	for i := 0; i < 7; i++ {
		if i%2 == 0 {
			continue
		}
		label := weekdayShort[(int(weekStart)+i)%7]
		y := topPad + i*(cellSize+cellGap) + cellSize - 1
		fmt.Fprintf(b, `
  <text x="%d" y="%d" font-size="%d" fill="%s" text-anchor="end">%s</text>`,
			leftPad-4, y, fontAxis, t.Muted, label)
	}

	// Month labels printed the first time each month's 1st-of-the-month day
	// appears in a week column within this half. Labels that would land
	// within ~20 px of the right edge are skipped.
	monthLabelMaxX := 340 - 20
	lastMonth := time.Month(0)
	for w := startWeek; w < endWeek; w++ {
		first := cells[w*7].Date
		if first.IsZero() || first.Day() > 7 || first.Month() == lastMonth {
			continue
		}
		lastMonth = first.Month()
		x := leftPad + (w-startWeek)*(cellSize+cellGap)
		if x > monthLabelMaxX {
			continue
		}
		fmt.Fprintf(b, `
  <text x="%d" y="%d" font-size="%d" fill="%s">%s</text>`,
			x, topPad-4, fontAxis, t.Muted, first.Month().String()[:3])
	}

	// Cells for this half.
	for w := startWeek; w < endWeek; w++ {
		for d := 0; d < 7; d++ {
			cell := cells[w*7+d]
			if cell.Date.IsZero() {
				continue
			}
			fill := ramp[bucketFor(cell.Count, limits)]
			x := leftPad + (w-startWeek)*(cellSize+cellGap)
			y := topPad + d*(cellSize+cellGap)
			fmt.Fprintf(b, `
  <rect x="%d" y="%d" width="%d" height="%d" rx="1.5" fill="%s"><title>%s — %d</title></rect>`,
				x, y, cellSize, cellSize, fill,
				cell.Date.Format("2006-01-02"), cell.Count)
		}
	}
}

// writeHeatmapTotal prints the window's contribution sum in the gutter right
// of the grid, which ends at x=272 even for a 54-week grid (27 weeks per
// half), so a right-anchored value at x=330 has 58 px: a compactInt value is
// at most 4 characters, 48 px at 20 px. The caption sits at baseY, level with
// the bottom of the top half.
func writeHeatmapTotal(b *strings.Builder, days []github.DailyContribution, baseY int, t theme.Theme) {
	total := 0
	for _, d := range days {
		total += d.Count
	}
	fmt.Fprintf(b, `
  <text x="330" y="%d" font-size="20" font-weight="700" fill="%s" text-anchor="end">%s</text>
  <text x="330" y="%d" font-size="%d" fill="%s" text-anchor="end">total</text>`,
		baseY-14, t.Accent, compactInt(total),
		baseY, fontAxis, t.Text)
}

// padToWeekGrid prepends zero-date slots so the returned slice is a clean
// weeks×7 grid where row 0 corresponds to the configured weekStart. For
// example, with weekStart = time.Monday, a series beginning on a Thursday
// gets 3 leading blanks so row 0 stays Monday.
func padToWeekGrid(days []github.DailyContribution, weekStart time.Weekday) []github.DailyContribution {
	if len(days) == 0 {
		return nil
	}
	offset := (int(days[0].Date.Weekday()) - int(weekStart) + 7) % 7
	grid := make([]github.DailyContribution, offset+len(days))
	copy(grid[offset:], days)
	// Round trailing remainder up to a full week so the grid is rectangular.
	if rem := len(grid) % 7; rem != 0 {
		grid = append(grid, make([]github.DailyContribution, 7-rem)...)
	}
	return grid
}

// weekdayShort is the 3-letter weekday name at index = int(time.Weekday).
// Shared by the heatmap and punch-card row labels so the two cards agree on
// spelling.
var weekdayShort = [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

// heatmapRamp returns the five cell colors, from an empty day (bucket 0, a
// faint accent tint) to the busiest day (bucket 4, the accent). Bucket 0 is
// tinted rather than the bare background so zero days still draw a cell and
// the calendar has no holes.
func heatmapRamp(t theme.Theme) [5]string {
	return [5]string{
		mixHex(t.Background, t.Accent, 0.12),
		mixHex(t.Background, t.Accent, 0.25),
		mixHex(t.Background, t.Accent, 0.50),
		mixHex(t.Background, t.Accent, 0.75),
		mixHex(t.Background, t.Accent, 1.00),
	}
}

// quartileLimits returns the upper bounds of ramp buckets 1 to 3: the 25th,
// 50th and 75th percentile of the active days' counts. Days above the third
// bound land in bucket 4.
func quartileLimits(cells []github.DailyContribution) [3]int {
	var active []int
	for _, c := range cells {
		if c.Count > 0 {
			active = append(active, c.Count)
		}
	}
	var out [3]int
	if len(active) == 0 {
		return out
	}
	sort.Ints(active)
	for i := range out {
		out[i] = active[(len(active)-1)*(i+1)/4]
	}
	return out
}

// bucketFor maps a day's count to a ramp index: 0 for no contributions,
// otherwise the first quartile bucket whose bound holds it, so any active
// day gets at least bucket 1. The busiest count always gets the full accent,
// even when ties collapse the quartiles (one commit every active day).
func bucketFor(count int, limits [3]int) int {
	if count <= 0 {
		return 0
	}
	if count >= limits[2] && limits[0] == limits[2] {
		return 4
	}
	for i, l := range limits {
		if count <= l {
			return i + 1
		}
	}
	return 4
}

// mixHex blends two "#rrggbb" or "#rrggbbaa" colors at the given ratio
// (0 returns a, 1 returns b). Opaque inputs blend channel by channel and
// return "#rrggbb". When either input carries alpha, the blend runs on
// premultiplied RGBA and returns "#rrggbbaa", so a transparent background
// fades the accent in rather than blending from black, and a translucent
// accent keeps its alpha. Unparseable inputs fall back to b so a
// misconfigured theme still renders.
func mixHex(a, b string, ratio float64) string {
	ar, ag, ab, aa, ok := parseHex(a)
	br, bg, bb, ba, okb := parseHex(b)
	if !ok || !okb {
		return b
	}
	if aa == 255 && ba == 255 {
		r := int(float64(ar)*(1-ratio) + float64(br)*ratio)
		g := int(float64(ag)*(1-ratio) + float64(bg)*ratio)
		bl := int(float64(ab)*(1-ratio) + float64(bb)*ratio)
		return fmt.Sprintf("#%02x%02x%02x", r, g, bl)
	}
	wa := float64(aa) / 255 * (1 - ratio)
	wb := float64(ba) / 255 * ratio
	alpha := wa + wb
	if alpha == 0 {
		return fmt.Sprintf("#%02x%02x%02x00", ar, ag, ab)
	}
	ch := func(x, y int) int {
		return int(math.Round((float64(x)*wa + float64(y)*wb) / alpha))
	}
	return fmt.Sprintf("#%02x%02x%02x%02x",
		ch(ar, br), ch(ag, bg), ch(ab, bb), int(math.Round(alpha*255)))
}

// parseHex reads "#rrggbb" (alpha 255) or "#rrggbbaa".
func parseHex(s string) (r, g, b, a int, ok bool) {
	if (len(s) != 7 && len(s) != 9) || s[0] != '#' {
		return 0, 0, 0, 0, false
	}
	a = 255
	var err error
	if len(s) == 9 {
		_, err = fmt.Sscanf(s[1:], "%02x%02x%02x%02x", &r, &g, &b, &a)
	} else {
		_, err = fmt.Sscanf(s[1:], "%02x%02x%02x", &r, &g, &b)
	}
	if err != nil {
		return 0, 0, 0, 0, false
	}
	return r, g, b, a, true
}
