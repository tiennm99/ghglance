package card

import (
	"fmt"
	"strings"

	"github.com/tiennm99/ghglance/internal/theme"
)

// barRow is one line of a ranked list: a colored dot, a name, a bar sized
// against the list's largest value, and the value printed on the right.
type barRow struct {
	color string // dot color; empty falls back to the accent
	name  string
	value int
	label string // printed value, e.g. "42 ★"
}

// Ranked-list geometry shared by the top-starred, top-commit and outside-PR
// cards. The name gets about 160 px (22 characters at the body font) and the
// bar ends at x=262, leaving 72 px for a value of up to 10 characters.
const (
	barRowX       = 20
	barRowDY      = 20
	barRowBarX    = 196
	barRowBarW    = 66
	barRowBarH    = 10
	barRowValueX  = 334
	barRowNameMax = 22
)

// writeBarRows draws rows starting at baseline y0, one every barRowDY px.
func writeBarRows(b *strings.Builder, rows []barRow, y0 int, t theme.Theme) {
	maxVal := 1
	for _, r := range rows {
		maxVal = max(maxVal, r.value)
	}
	for i, r := range rows {
		y := y0 + i*barRowDY
		fmt.Fprintf(b, `
  <circle cx="%d" cy="%d" r="4" fill="%s"/>
  <text x="%d" y="%d" font-size="%d" fill="%s">%s</text>`,
			barRowX+4, y-4, colorOrAccent(r.color, t.Accent),
			barRowX+14, y, fontBody, t.Text, escapeXML(truncate(r.name, barRowNameMax)))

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
  <text x="25" y="100" font-size="13" fill="%s">%s</text>`, t.Muted, escapeXML(msg))
}
