package card

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
)

// renderDonutCard draws a donut chart with a left-side legend. Shared by the
// languages-by-size and most-commit-language cards. Up to topN slices are
// shown; smaller slices are grouped into "Other". hole is the total printed in
// the middle of the ring.
func renderDonutCard(title, note string, stats []github.LangStat, hole donutHole, t theme.Theme) []byte {
	const (
		topN       = 7
		cx         = 255  // donut centre x
		cy         = 111  // donut centre y, level with the legend's middle
		outerR     = 57.0 // donut outer radius
		innerR     = 39.0 // donut hole, wide enough for 4 headline characters
		legendX    = cardInset
		legendY0   = 55
		legendDY   = 20
		legendPctX = 175 // right edge of the percentage column
		// fullRing is the share from which one slice is drawn as the whole
		// ring: past it the printed ends of its arcs can coincide.
		fullRing = 0.9999
	)

	stats = collapseOther(stats, topN, t.Muted)

	var b strings.Builder
	b.WriteString(header(t, title, note))

	if len(stats) == 0 {
		writeEmpty(&b, "No data available.", t)
		b.WriteString(footer)
		return []byte(b.String())
	}

	var total int64
	for _, s := range stats {
		total += s.Value
	}

	// Legend (square + name + percentage).
	for i, s := range stats {
		pct := 100 * float64(s.Value) / float64(total)
		y := legendY0 + i*legendDY
		fmt.Fprintf(&b, `
  <circle cx="%d" cy="%d" r="4" fill="%s"/>
  <text x="%d" y="%d" font-size="%d" fill="%s">%s</text>
  <text x="%d" y="%d" font-size="%d" font-weight="600" fill="%s" text-anchor="end">%s</text>`,
			legendX+4, y-4, colorOrAccent(s.Color, t.Accent),
			legendX+14, y, fontBody, t.Text, escapeXML(legendName(s.Name)),
			legendPctX, y, fontBody, t.Text, pctLabel(pct))
	}

	// Donut slices. One slice that fills the ring, alone or beside slivers too
	// thin to see, is a stroked circle because an SVG arc from P back to P
	// draws nothing. stats is sorted, so the first slice is the largest.
	if len(stats) == 1 || float64(stats[0].Value)/float64(total) > fullRing {
		s := stats[0]
		fmt.Fprintf(&b, `
  <circle cx="%d" cy="%d" r="%.2f" fill="none" stroke="%s" stroke-width="%.2f"/>`,
			cx, cy, (outerR+innerR)/2, colorOrAccent(s.Color, t.Accent), outerR-innerR)
	} else {
		start := -math.Pi / 2 // 12 o'clock start
		for _, s := range stats {
			angle := 2 * math.Pi * float64(s.Value) / float64(total)
			end := start + angle
			large := 0
			if angle > math.Pi {
				large = 1
			}
			sx, sy := polar(cx, cy, outerR, start)
			ex, ey := polar(cx, cy, outerR, end)
			isx, isy := polar(cx, cy, innerR, end)
			iex, iey := polar(cx, cy, innerR, start)
			fmt.Fprintf(&b, `
  <path d="M%.2f,%.2f A%.2f,%.2f 0 %d 1 %.2f,%.2f L%.2f,%.2f A%.2f,%.2f 0 %d 0 %.2f,%.2f Z" fill="%s" stroke="%s" stroke-width="1.5"/>`,
				sx, sy, outerR, outerR, large, ex, ey,
				isx, isy, innerR, innerR, large, iex, iey,
				colorOrAccent(s.Color, t.Accent), t.Background)
			start = end
		}
	}

	if hole.value != "" {
		fmt.Fprintf(&b, `
  <text x="%d" y="%d" font-size="%d" font-weight="700" fill="%s" text-anchor="middle">%s</text>
  <text x="%d" y="%d" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
			cx, cy+6, fontHero, t.Accent, escapeXML(hole.value),
			cx, cy+20, fontNote, t.Text, escapeXML(hole.unit))
	}

	b.WriteString(footer)
	return []byte(b.String())
}

// legendName fits a language name into the legend. Up to 16 characters print
// in full, so "Jupyter Notebook" does; a longer name is cut at 14, because
// wide letters cut at 16 would run into the percentage.
func legendName(name string) string {
	if utf8.RuneCountInString(name) <= 16 {
		return name
	}
	return truncate(name, 14)
}

// donutHole is the total behind a donut's percentages: a headline value of
// at most 4 characters and its unit. The zero value leaves the hole empty.
type donutHole struct {
	value string
	unit  string
}

// polar returns the cartesian coordinate at (r, angle) around (cx, cy).
// Angle is in radians, measured clockwise from 3 o'clock (standard SVG).
func polar(cx, cy float64, r, angle float64) (float64, float64) {
	return cx + r*math.Cos(angle), cy + r*math.Sin(angle)
}

// collapseOther caps the legend at n rows. If there are more than n inputs
// it keeps the top (n-1) named slices and folds everything past that into a
// single "Other" row — so n counts TOTAL rows (Other inclusive), matching
// what readers count when they glance at the legend. "Other" takes
// otherColor (the theme's Muted) rather than the accent fallback, which can
// match a real language's colour. The result is a new slice; in is never
// modified.
func collapseOther(in []github.LangStat, n int, otherColor string) []github.LangStat {
	if len(in) <= n {
		return in
	}
	out := make([]github.LangStat, 0, n)
	out = append(out, in[:n-1]...)
	var rest int64
	for _, s := range in[n-1:] {
		rest += s.Value
	}
	out = append(out, github.LangStat{Name: "Other", Color: otherColor, Value: rest})
	return out
}

func colorOrAccent(c, fallback string) string {
	if c == "" {
		return fallback
	}
	return c
}

// pctLabel formats a legend share as a whole percentage. A nonzero share
// that would round to zero prints as "<1%" so a visible slice never reads
// "0%"; halves round away from zero (2.5 -> 3%) rather than to even.
func pctLabel(pct float64) string {
	if pct > 0 && pct < 1 {
		return "&lt;1%"
	}
	return fmt.Sprintf("%d%%", int(math.Round(pct)))
}
