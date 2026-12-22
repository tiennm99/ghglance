package card

import (
	"fmt"
	"strings"

	"github.com/tiennm99/ghglance/v4/internal/theme"
)

// barRow is one line of a ranked list: a bar sized against the list's largest
// value with an optional colored dot and the name printed over it, and the
// value on the right.
type barRow struct {
	color string // dot color; empty draws a hollow dot
	name  string
	value int
	label string // printed value, e.g. "42 ★"
}

// Ranked-list geometry, at 7.2 px per character of the body font. The bar is
// a faint tint behind the name, so it can span x=20 to 260 and the name gets
// the same width: 30 characters from x=39 end at 255 beside a dot, 32 from
// x=26 end at 256.4 without one. The value is right-anchored at x=320, the
// 20 px margin every other card keeps, leaving room for up to 8 characters
// ("12,345 ★"), which start at 262.4; starLabel compacts from 1,000, so a
// star label takes at most 6 ("123k ★").
const (
	barRowDY            = 20
	barRowBarX          = 20
	barRowBarW          = 240
	barRowBarH          = 17
	barRowMinW          = 4  // shortest bar, so the smallest value still shows
	barRowMinWDots      = 17 // the same beside a dot, ending 4 px past it
	barRowDotX          = 29
	barRowNameX         = 39
	barRowNameXNoDots   = 26
	barRowValueX        = 320
	barRowNameMax       = 30
	barRowNameMaxNoDots = 32
)

// barRowTint is the bar's fill: the background with some accent mixed in,
// faint enough for the names printed on it.
func barRowTint(t theme.Theme) string {
	return mixHex(t.Background, t.Accent, 0.22)
}

// writeRepoDot draws a repo's language dot. A repo with no language gets a
// ring of the same size, since any filled color could read as a language.
func writeRepoDot(b *strings.Builder, cx, cy int, color string, t theme.Theme) {
	if color == "" {
		fmt.Fprintf(b, `
  <circle cx="%d" cy="%d" r="3.25" fill="none" stroke="%s" stroke-width="1.5"/>`, cx, cy, t.Muted)
		return
	}
	fmt.Fprintf(b, `
  <circle cx="%d" cy="%d" r="4" fill="%s"/>`, cx, cy, color)
}

// writeBarRows draws rows starting at baseline y0, one every barRowDY px.
// withDots draws each row's language dot; a list whose dots would all share
// one color passes false, and its names start where the dot would sit.
func writeBarRows(b *strings.Builder, rows []barRow, y0 int, withDots bool, t theme.Theme) {
	maxVal := 1
	for _, r := range rows {
		maxVal = max(maxVal, r.value)
	}
	tint := barRowTint(t)
	minW := float64(barRowMinW)
	if withDots {
		minW = barRowMinWDots
	}
	for i, r := range rows {
		y := y0 + i*barRowDY
		bw := max(minW, float64(barRowBarW)*float64(r.value)/float64(maxVal))
		fmt.Fprintf(b, `
  <rect x="%d" y="%d" width="%.2f" height="%d" rx="3" fill="%s"/>`,
			barRowBarX, y-13, bw, barRowBarH, tint)

		nameX, nameMax := barRowNameXNoDots, barRowNameMaxNoDots
		if withDots {
			writeRepoDot(b, barRowDotX, y-4, r.color, t)
			nameX, nameMax = barRowNameX, barRowNameMax
		}
		fmt.Fprintf(b, `
  <text x="%d" y="%d" font-size="%d" fill="%s">%s</text>
  <text x="%d" y="%d" font-size="%d" font-weight="600" fill="%s" text-anchor="end">%s</text>`,
			nameX, y, fontBody, t.Text, escapeXML(truncate(r.name, nameMax)),
			barRowValueX, y, fontBody, t.Text, escapeXML(r.label))
	}
}

// writeEmpty prints the muted placeholder a card shows when it has no data.
func writeEmpty(b *strings.Builder, msg string, t theme.Theme) {
	fmt.Fprintf(b, `
  <text x="%d" y="%d" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
		cardW/2, (titleY+cardH)/2+4, fontBody, t.Muted, escapeXML(msg))
}
