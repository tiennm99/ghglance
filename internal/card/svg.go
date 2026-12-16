package card

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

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
// don't split mid-codepoint. Used by every row-style card to make sure a
// pathological name / company / location can't push the card's right edge
// out past the 340 px frame.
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
	cardW      = 340
	cardH      = 200
	cardInset  = 20 // left and right margin of every element
	titleY     = 30 // baseline of the title and its note
	charWidth  = 0.6
	maxRowsBox = 6 // rows that fill a row-style card's body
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
	return float64(utf8.RuneCountInString(s)) * float64(size) * charWidth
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
	maxChars := int(math.Floor(budget / (fontTitle * charWidth)))
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" font-family="'Segoe UI', Ubuntu, Sans-Serif">
  <rect x="0.5" y="0.5" width="%d" height="%d" rx="6" fill="%s" stroke="%s" stroke-opacity="%.2f"/>
  <text x="%d" y="%d" font-size="%d" font-weight="600" fill="%s">%s</text>`,
		cardW, cardH, cardW, cardH,
		cardW-1, cardH-1, t.Background, t.Stroke, t.StrokeOpacity,
		cardInset, titleY, fontTitle, t.Title, escapeXML(truncate(title, maxChars)))
	if note != "" {
		fmt.Fprintf(&b, `
  <text x="%d" y="%d" font-size="%d" fill="%s" text-anchor="end">%s</text>`,
			cardW-cardInset, titleY, fontNote, t.Text, escapeXML(note))
	}
	return b.String()
}

// iconRow is one line of a row-style card: an Octicon, a label and an
// optional value right-aligned in the accent color.
type iconRow struct {
	icon  string // raw SVG path(s) from icons.go
	label string
	value string
}

// Row geometry shared by the profile and stats cards.
const (
	rowY0      = 68 // first baseline when all maxRowsBox rows are present
	rowDY      = 20
	rowIconSz  = 12
	rowMaxText = 40 // label characters before truncation
)

// writeIconRows draws rows centred vertically in the card body.
func writeIconRows(b *strings.Builder, rows []iconRow, t theme.Theme) {
	y0 := rowY0 + (maxRowsBox-len(rows))*rowDY/2
	scale := float64(rowIconSz) / 16.0
	for i, r := range rows {
		y := y0 + i*rowDY
		fmt.Fprintf(b, `
  <g transform="translate(%d,%d) scale(%.3f)" fill="%s">%s</g>
  <text x="%d" y="%d" font-size="%d" fill="%s">%s</text>`,
			cardInset, y-rowIconSz+2, scale, t.Muted, r.icon,
			cardInset+rowIconSz+8, y, fontBody, t.Text, escapeXML(truncate(r.label, rowMaxText)))
		if r.value != "" {
			fmt.Fprintf(b, `
  <text x="%d" y="%d" font-size="%d" font-weight="600" fill="%s" text-anchor="end">%s</text>`,
				cardW-cardInset, y, fontBody, t.Accent, escapeXML(r.value))
		}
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
			cx, y, fontHero, t.Accent, escapeXML(c.value),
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
