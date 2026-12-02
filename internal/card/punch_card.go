package card

import (
	"fmt"
	"math"
	"strings"

	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
)

type punchCard struct{}

func (punchCard) Filename() string { return "punch-card.svg" }

// SVG draws last-year commits as a weekday by hour grid of dots, each dot's
// area proportional to its commit count, so the busiest slots read at a
// glance and the interaction between day and hour stays visible.
func (punchCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	const (
		leftPad = 42
		topPad  = 48
		pitchX  = 12
		pitchY  = 17
		maxR    = 5.5
	)

	title := "Punch Card (last year"
	if p.UTCOffsetLabel != "" {
		title += ", " + p.UTCOffsetLabel
	}
	title += ")"

	var b strings.Builder
	b.WriteString(header(340, 200, t.Background, t.Stroke, t.StrokeOpacity, t.Title, title))

	maxCount := 0
	for _, row := range p.PunchCard {
		for _, n := range row {
			maxCount = max(maxCount, n)
		}
	}
	if maxCount == 0 {
		writeEmpty(&b, "No commit data available.", t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}

	for i := 0; i < 7; i++ {
		day := (int(p.WeekStart) + i) % 7
		cy := topPad + i*pitchY
		fmt.Fprintf(&b, `
  <text x="%d" y="%d" font-size="%d" fill="%s" text-anchor="end">%s</text>`,
			leftPad-8, cy+4, fontAxis, t.Muted, weekdayShort[day])
		for h := 0; h < 24; h++ {
			cx := leftPad + h*pitchX
			n := p.PunchCard[day][h]
			if n == 0 {
				fmt.Fprintf(&b, `
  <circle cx="%d" cy="%d" r="1" fill="%s" fill-opacity="0.35"/>`, cx, cy, t.Muted)
				continue
			}
			r := math.Max(1.5, maxR*math.Sqrt(float64(n)/float64(maxCount)))
			fmt.Fprintf(&b, `
  <circle cx="%d" cy="%d" r="%.2f" fill="%s"><title>%s %02d:00 — %d</title></circle>`,
				cx, cy, r, t.Accent, weekdayShort[day], h, n)
		}
	}
	for h := 0; h < 24; h += 3 {
		fmt.Fprintf(&b, `
  <text x="%d" y="%d" font-size="%d" fill="%s" text-anchor="middle">%d</text>`,
			leftPad+h*pitchX, topPad+7*pitchY+2, fontAxis, t.Muted, h)
	}
	fmt.Fprintf(&b, `
  <text x="170" y="190" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
		fontAxis, t.Text, escapeXML(punchPeakCaption(p, maxCount)))

	b.WriteString(footer)
	return []byte(b.String()), nil
}

// punchPeakCaption names the busiest slot, which also gives the dots the
// scale they otherwise lack. Ties go to the first slot in display order:
// rows from the configured week start, then hours.
func punchPeakCaption(p *github.Profile, maxCount int) string {
	for i := 0; i < 7; i++ {
		day := (int(p.WeekStart) + i) % 7
		for h := 0; h < 24; h++ {
			if p.PunchCard[day][h] == maxCount {
				return fmt.Sprintf("Busiest: %s %02d:00 · %s %s",
					weekdayShort[day], h, formatInt(maxCount), plural(maxCount, "commit"))
			}
		}
	}
	return ""
}
