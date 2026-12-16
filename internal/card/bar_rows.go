package card

import (
	"fmt"
	"strings"

	"github.com/tiennm99/ghglance/v3/internal/theme"
)

// barRow is one line of a ranked list: an optional colored dot, a name, a bar
// sized against the list's largest value, and the value printed on the right.
type barRow struct {
	color string // dot color; empty falls back to the accent
	name  string
	value int
	label string // printed value, e.g. "42 ★"
}

// Ranked-list geometry shared by the top-starred, top-commit and outside-PR
// cards, at 7.2 px per character of the body font. A dotted name starts at
// x=34 and gets 24 characters (173 px); a dotless one starts 14 px further
// left at x=20 and gets 26 (187 px), both ending before the bar at x=210.
// The bar ends at x=262 and the value is right-anchored at x=320, the 20 px
// right margin every other card keeps, leaving 58 px for a value of up to
// 8 characters ("12,345 ★"); starLabel compacts from 1,000, so a star label
// takes at most 6 ("123k ★").
const (
	barRowX             = 20
	barRowDY            = 20
	barRowBarX          = 210
	barRowBarW          = 52
	barRowBarH          = 10
	barRowValueX        = 320
	barRowNameMax       = 24
	barRowNameMaxNoDots = 26
)

// writeBarRows draws rows starting at baseline y0, one every barRowDY px.
// withDots draws each row's language dot; a list whose dots would all share
// one color passes false, and its names start where the dot would sit.
func writeBarRows(b *strings.Builder, rows []barRow, y0 int, withDots bool, t theme.Theme) {
	maxVal := 1
	for _, r := range rows {
		maxVal = max(maxVal, r.value)
	}
	for i, r := range rows {
		y := y0 + i*barRowDY
		nameX, nameMax := barRowX, barRowNameMaxNoDots
		if withDots {
			fmt.Fprintf(b, `
  <circle cx="%d" cy="%d" r="4" fill="%s"/>`,
				barRowX+4, y-4, colorOrAccent(r.color, t.Accent))
			nameX, nameMax = barRowX+14, barRowNameMax
		}
		fmt.Fprintf(b, `
  <text x="%d" y="%d" font-size="%d" fill="%s">%s</text>`,
			nameX, y, fontBody, t.Text, escapeXML(truncate(r.name, nameMax)))

		bw := float64(barRowBarW) * float64(r.value) / float64(maxVal)
		fmt.Fprintf(b, `
  <rect x="%d" y="%d" width="%d" height="%d" rx="3" fill="%s" fill-opacity="0.15"/>
  <rect x="%d" y="%d" width="%.2f" height="%d" rx="3" fill="%s"/>`,
			barRowBarX, y-barRowBarH+2, barRowBarW, barRowBarH, t.Accent,
			barRowBarX, y-barRowBarH+2, bw, barRowBarH, t.Accent)

		fmt.Fprintf(b, `
  <text x="%d" y="%d" font-size="%d" font-weight="600" fill="%s" text-anchor="end">%s</text>`,
			barRowValueX, y, fontBody, t.Accent, escapeXML(r.label))
	}
}

// writeEmpty prints the muted placeholder a card shows when it has no data.
func writeEmpty(b *strings.Builder, msg string, t theme.Theme) {
	fmt.Fprintf(b, `
  <text x="%d" y="%d" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
		cardW/2, (titleY+cardH)/2+4, fontBody, t.Muted, escapeXML(msg))
}
