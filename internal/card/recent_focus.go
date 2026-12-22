package card

import (
	"fmt"
	"math"
	"strings"

	"github.com/tiennm99/ghglance/v3/internal/github"
	"github.com/tiennm99/ghglance/v3/internal/theme"
)

type recentFocusCard struct{}

func (recentFocusCard) Filename() string { return "recent-focus.svg" }

// Recent-focus geometry: a 20-character name from x=34 ends at 178, the
// weekly bars span 186 to 269, and a 7-character total starts at 269.6.
const (
	recentNameX   = 34
	recentNameMax = 20
	recentBarX    = 186
	recentBarDX   = 7
	recentBarW    = 6
	recentBarH    = 12.0 // a row's busiest week
	recentMinBarH = 1.0
)

// SVG lists the public repos with the most commits in the last 12 weeks, each
// with a bar per week. Every row scales to its own busiest week, so a small
// repo's rhythm stays visible beside a big one; the printed total carries the
// size. Private repos and repos of orgs whose membership the user keeps hidden
// are left out.
func (recentFocusCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	var repos []github.RecentRepo
	for _, r := range p.RecentRepos {
		if !r.Repo.IsPrivate && !p.HidesOwner(r.Repo.Owner) {
			repos = append(repos, r)
		}
	}
	if len(repos) > maxTopRepoRows {
		repos = repos[:maxTopRepoRows]
	}

	var b strings.Builder
	b.WriteString(header(t, "Recent Focus", "public · last 12 weeks"))
	if len(repos) == 0 {
		writeEmpty(&b, "No public commits in the last 12 weeks.", t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}

	quiet := mixHex(t.Background, t.Accent, 0.25)
	for i, r := range repos {
		y := 55 + i*barRowDY
		fmt.Fprintf(&b, `
  <circle cx="24" cy="%d" r="4" fill="%s"/>
  <text x="%d" y="%d" font-size="%d" fill="%s">%s</text>`,
			y-4, colorOrAccent(r.Repo.PrimaryColor, t.Accent),
			recentNameX, y, fontBody, t.Text, escapeXML(truncate(repoDisplayName(r.Repo, p), recentNameMax)))

		peak := 1
		for _, n := range r.Weeks {
			peak = max(peak, n)
		}
		for w, n := range r.Weeks {
			h, fill := recentMinBarH, quiet
			if n > 0 {
				h, fill = math.Max(recentMinBarH, recentBarH*float64(n)/float64(peak)), t.Accent
			}
			fmt.Fprintf(&b, `
  <rect x="%d" y="%.2f" width="%d" height="%.2f" fill="%s"/>`,
				recentBarX+recentBarDX*w, float64(y)-h, recentBarW, h, fill)
		}

		fmt.Fprintf(&b, `
  <text x="%d" y="%d" font-size="%d" font-weight="600" fill="%s" text-anchor="end">%s</text>`,
			barRowValueX, y, fontBody, t.Accent, recentTotalLabel(r))
	}
	b.WriteString(footer)
	return []byte(b.String()), nil
}

// recentTotalLabel prints a repo's commit total, with a "+" when the sample
// ended inside the 12 weeks. It compacts from 100,000, where the full number
// would run into the bars.
func recentTotalLabel(r github.RecentRepo) string {
	label := heroInt(r.Total)
	if r.Capped {
		label += "+"
	}
	return label
}
