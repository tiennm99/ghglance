package card

import (
	"fmt"
	"strings"

	"github.com/tiennm99/ghglance/internal/github"
	"github.com/tiennm99/ghglance/internal/theme"
)

type outsidePRsCard struct{}

func (outsidePRsCard) Filename() string { return "outside-prs.svg" }

// maxOutsideRepoRows fits under the headline numbers in the 200 px frame.
const maxOutsideRepoRows = 4

// SVG renders the user's PRs to public repos they don't own: merged count,
// merge rate and open count as headline numbers, a muted line with the other
// counts, then the repos that merged the most of them.
func (outsidePRsCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	var b strings.Builder
	b.WriteString(header(340, 200, t.Background, t.Stroke, t.StrokeOpacity, t.Title, "Outside PRs (last year)"))

	o := p.Outside
	if o == nil {
		writeEmpty(&b, "No data available.", t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}

	cols := []struct{ value, caption string }{
		{compactInt(o.Merged), "Merged"},
		{mergeRate(o.Merged, o.Closed), "Merge rate"},
		{compactInt(o.Open), "Open now"},
	}
	for i, c := range cols {
		cx := 70 + i*100
		fmt.Fprintf(&b, `
  <text x="%d" y="64" font-size="24" font-weight="700" fill="%s" text-anchor="middle">%s</text>
  <text x="%d" y="80" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
			cx, t.Accent, escapeXML(c.value),
			cx, fontAxis, t.Muted, c.caption)
	}
	fmt.Fprintf(&b, `
  <text x="170" y="100" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
		fontLabel, t.Muted, escapeXML(fmt.Sprintf("%s opened · %s closed · merged in %s repos",
			compactInt(o.Opened), compactInt(o.Closed), compactInt(o.MergedRepoCount))))

	repos := o.TopRepos
	if len(repos) > maxOutsideRepoRows {
		repos = repos[:maxOutsideRepoRows]
	}
	rows := make([]barRow, len(repos))
	for i, r := range repos {
		rows[i] = barRow{name: r.NameWithOwner, value: r.Merged, label: compactInt(r.Merged)}
	}
	writeBarRows(&b, rows, 122, t)

	b.WriteString(footer)
	return []byte(b.String()), nil
}

// mergeRate is merged / (merged + closed unmerged) as a whole percentage, or
// a dash when nothing was decided yet.
func mergeRate(merged, closed int) string {
	if merged+closed == 0 {
		return "—"
	}
	return fmt.Sprintf("%d%%", (100*merged+(merged+closed)/2)/(merged+closed))
}
