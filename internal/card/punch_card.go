package card

import (
	"fmt"
	"math"
	"strings"

	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
)

type punchCard struct{}

func (punchCard) Filename() string { return "punch-card.svg" }

// SVG draws last-year commits as a weekday by hour grid of dots, each dot's
// area proportional to its commit count and its shade set by the count's
// quartile, so the interaction between day and hour stays visible. The busiest
// slot gets the highlight.
func (punchCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	const (
		leftPad = 48
		topPad  = 48
		pitchX  = 11.6
		pitchY  = 17
		maxR    = 5.5
	)

	note := "last year"
	if p.UTCOffsetLabel != "" {
		note += " · " + p.UTCOffsetLabel
	}

	var b strings.Builder
	b.WriteString(header(t, "Punch Card", note))

	maxCount, total := 0, 0
	var counts []int
	for _, row := range p.PunchCard {
		for _, n := range row {
			maxCount = max(maxCount, n)
			total += n
		}
		counts = append(counts, row[:]...)
	}
	if maxCount == 0 {
		writeEmpty(&b, "No commit data available.", t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}

	limits := quartileLimitsInts(counts)
	shades := [5]string{ // by bucket; empty slots draw a muted dot instead
		1: mixHex(t.Background, t.Accent, 0.40),
		2: mixHex(t.Background, t.Accent, 0.60),
		3: mixHex(t.Background, t.Accent, 0.80),
		4: t.Accent,
	}
	for i := 0; i < 7; i++ {
		day := (int(p.WeekStart) + i) % 7
		cy := topPad + i*pitchY
		fmt.Fprintf(&b, `
  <text x="%d" y="%d" font-size="%d" fill="%s" text-anchor="end">%s</text>`,
			leftPad-8, cy+4, fontNote, t.Muted, weekdayShort[day])
		for h := 0; h < 24; h++ {
			cx := leftPad + float64(h)*pitchX
			n := p.PunchCard[day][h]
			if n == 0 {
				fmt.Fprintf(&b, `
  <circle cx="%.1f" cy="%d" r="1" fill="%s" fill-opacity="0.35"/>`, cx, cy, t.Muted)
				continue
			}
			fill := shades[bucketFor(n, limits)]
			if n == maxCount {
				fill = t.Highlight
			}
			r := math.Max(1.5, maxR*math.Sqrt(float64(n)/float64(maxCount)))
			fmt.Fprintf(&b, `
  <circle cx="%.1f" cy="%d" r="%.2f" fill="%s"><title>%s %02d:00 — %d</title></circle>`,
				cx, cy, r, fill, weekdayShort[day], h, n)
		}
	}
	for h := 0; h < 24; h += 3 {
		fmt.Fprintf(&b, `
  <text x="%.1f" y="%d" font-size="%d" fill="%s" text-anchor="middle">%d</text>`,
			leftPad+float64(h)*pitchX, topPad+7*pitchY+2, fontNote, t.Muted, h)
	}
	fmt.Fprintf(&b, `
  <text x="170" y="190" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
		fontNote, t.Text, escapeXML(punchPeakCaption(p, maxCount, total)))

	b.WriteString(footer)
	return []byte(b.String()), nil
}

// punchPeakCaption names the busiest slot and its share of the total, which
// also gives the dots the scale they otherwise lack. Ties go to the first slot in display order:
// rows from the configured week start, then hours.
func punchPeakCaption(p *github.Profile, maxCount, total int) string {
	for i := 0; i < 7; i++ {
		day := (int(p.WeekStart) + i) % 7
		for h := 0; h < 24; h++ {
			if p.PunchCard[day][h] == maxCount {
				return fmt.Sprintf("Busiest: %s %02d:00 · %s of %s %s",
					weekdayShort[day], h, heroInt(maxCount), heroInt(total), plural(total, "commit"))
			}
		}
	}
	return ""
}
