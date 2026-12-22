package card

import (
	"fmt"
	"strings"

	"github.com/tiennm99/ghglance/v3/internal/theme"
)

// escapeXML replaces the five XML-significant characters so user-controlled
// strings (names, repo names) can't break the SVG document or inject markup.
func escapeXML(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}

// truncate returns s clamped to at most n runes, appending "…" when the
// input was longer. Operates on runes so multi-byte strings (emoji, CJK)
// don't split mid-codepoint. For repo and language names, which are Latin;
// free text goes through truncateWidth.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimRight(string(r[:n-1]), ".") + "…"
}

// formatInt renders n with thousands separators (e.g. 12345 → "12,345").
func formatInt(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
		if len(s) > pre {
			b.WriteByte(',')
		}
	}
	for i := pre; i < len(s); i += 3 {
		b.WriteString(s[i : i+3])
		if i+3 < len(s) {
			b.WriteByte(',')
		}
	}
	out := b.String()
	if neg {
		return "-" + out
	}
	return out
}

// Card frame. Every card is the same size so any two sit side by side.
const (
	cardW     = 340
	cardH     = 200
	cardInset = 20 // left and right margin of every element
	titleY    = 30 // baseline of the title and its note
	charWidth = 0.6
)

// The four font sizes. Every text element uses one of them, so titles,
// content and notes read the same on every card:
//   - fontTitle: the card title
//   - fontBody: content (row labels and values, legends, list names, captions
//     under a big number)
//   - fontNote: notes (the title note, axis ticks, dates, chart captions)
//   - fontHero: a card's headline numbers
const (
	fontTitle = 15
	fontBody  = 12
	fontNote  = 10
	fontHero  = 28
)

// textWidth estimates the rendered width of s at size px.
func textWidth(s string, size int) float64 {
	w := 0.0
	for _, r := range s {
		w += runeWidth(r)
	}
	return w * float64(size)
}

// runeWidth is a rune's estimated width in em: 1 for East Asian wide
// characters and emoji, charWidth for the rest.
func runeWidth(r rune) float64 {
	switch {
	case r >= 0x231a && r <= 0x231b, r >= 0x23e9 && r <= 0x23f3, r >= 0x2600 && r <= 0x27bf,
		r >= 0x2b1b && r <= 0x2b1c, r == 0x2b50, r == 0x2b55,
		r >= 0x1100 && r <= 0x115f, r >= 0x2e80 && r <= 0xa4cf, r >= 0xac00 && r <= 0xd7a3,
		r >= 0xf900 && r <= 0xfaff, r >= 0xfe30 && r <= 0xfe6f, r >= 0xff00 && r <= 0xff60,
		r >= 0xffe0 && r <= 0xffe6, r >= 0x1f000 && r <= 0x1faff, r >= 0x20000 && r <= 0x3fffd:
		return 1
	}
	return charWidth
}

// truncateWidth cuts s, with an ellipsis, so its estimated width at size px
// fits maxPx. Free text such as a display name goes through it rather than
// truncate, since a CJK character is almost twice as wide as a Latin one.
func truncateWidth(s string, maxPx float64, size int) string {
	const slack = 0.01 // float rounding on a string that fits exactly
	if textWidth(s, size) <= maxPx+slack {
		return s
	}
	w := charWidth * float64(size) // the ellipsis
	for i, r := range s {
		w += runeWidth(r) * float64(size)
		if w > maxPx+slack {
			return strings.TrimRight(s[:i], ".") + "…"
		}
	}
	return s
}

// header opens the SVG, draws the frame, the title on the left and an
// optional note (the period, a timezone, a total) right-aligned on the same
// baseline. Notes use the text color: muted is too faint for data at 10 px
// on several light themes. A title too long for the space left by the
// note is truncated, never shrunk, so every title has the same size.
func header(t theme.Theme, title, note string) string {
	budget := float64(cardW - 2*cardInset)
	if note != "" {
		budget -= textWidth(note, fontNote) + 12
	}
	title = truncateWidth(title, budget, fontTitle)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" font-family="'Segoe UI', Ubuntu, Sans-Serif">
  <rect x="0.5" y="0.5" width="%d" height="%d" rx="6" fill="%s" stroke="%s" stroke-opacity="%.2f"/>
  <text x="%d" y="%d" font-size="%d" font-weight="600" fill="%s">%s</text>`,
		cardW, cardH, cardW, cardH,
		cardW-1, cardH-1, t.Background, t.Stroke, t.StrokeOpacity,
		cardInset, titleY, fontTitle, t.Title, escapeXML(title))
	if note != "" {
		fmt.Fprintf(&b, `
  <text x="%d" y="%d" font-size="%d" fill="%s" text-anchor="end">%s</text>`,
			cardW-cardInset, titleY, fontNote, t.Text, escapeXML(note))
	}
	return b.String()
}

// iconRow is one line of a row-style card: an Octicon and a label.
type iconRow struct {
	icon  string // raw SVG path(s) from icons.go
	label string
}

// Icon-row geometry.
const (
	rowDY      = 20
	rowIconSz  = 12
	rowMaxText = 40 // Latin characters a label has room for
)

// writeIconRows draws rows starting at baseline y0, one every rowDY px.
func writeIconRows(b *strings.Builder, rows []iconRow, y0 int, t theme.Theme) {
	scale := float64(rowIconSz) / 16.0
	for i, r := range rows {
		y := y0 + i*rowDY
		fmt.Fprintf(b, `
  <g transform="translate(%d,%d) scale(%.3f)" fill="%s">%s</g>
  <text x="%d" y="%d" font-size="%d" fill="%s">%s</text>`,
			cardInset, y-rowIconSz+2, scale, t.Muted, r.icon,
			cardInset+rowIconSz+8, y, fontBody, t.Text, escapeXML(truncateWidth(r.label, rowMaxText*fontBody*charWidth, fontBody)))
	}
}

// hero is one headline number with its label and an optional detail line.
type hero struct {
	value  string
	label  string
	detail string
}

// heroInt formats a headline number so it fits its third of the card: in
// full below 100,000 ("12,345"), compact from there ("123k", "1.2M").
func heroInt(n int) string {
	if n < 100_000 {
		return formatInt(n)
	}
	return compactInt(n)
}

// writeHeroes draws headline numbers in equal columns across the card, the
// number's baseline at y.
func writeHeroes(b *strings.Builder, cols []hero, y int, t theme.Theme) {
	colW := cardW / len(cols)
	for i, c := range cols {
		cx := colW*i + colW/2
		fmt.Fprintf(b, `
  <text x="%d" y="%d" font-size="%d" font-weight="700" fill="%s" text-anchor="middle">%s</text>
  <text x="%d" y="%d" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
			cx, y, fontHero, textAccent(t), escapeXML(c.value),
			cx, y+22, fontBody, t.Text, escapeXML(c.label))
		if c.detail != "" {
			fmt.Fprintf(b, `
  <text x="%d" y="%d" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
				cx, y+40, fontNote, t.Text, escapeXML(c.detail))
		}
	}
}

const footer = `
</svg>`
