package card

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
)

type outsidePRsCard struct{}

func (outsidePRsCard) Filename() string { return "outside-prs.svg" }

// maxOutsideRepoRows fits under the headline numbers in the 200 px frame.
const maxOutsideRepoRows = 4

// SVG renders the user's PRs to public repos they don't own: merged count
// and merge rate as headline numbers, a small line with the closed-unmerged
// and open counts, then the repos that merged the most of them. Merged and
// closed unmerged are the two counts the merge rate divides, so they sit
// together; the open count covers open PRs of any age, not just last year's.
func (outsidePRsCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	var b strings.Builder
	b.WriteString(header(340, 200, t.Background, t.Stroke, t.StrokeOpacity, t.Title, "Outside PRs (last year)"))

	o := p.Outside
	if o == nil {
		writeEmpty(&b, "No data available.", t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}
	if o.Merged == 0 && o.Closed == 0 && o.Open == 0 {
		writeEmpty(&b, "No outside PRs in the last year.", t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}

	cols := []struct{ value, caption string }{
		{compactInt(o.Merged), "Merged"},
		{mergeRate(o.Merged, o.Closed), "Merge rate"},
	}
	for i, c := range cols {
		cx := 110 + i*120
		fmt.Fprintf(&b, `
  <text x="%d" y="64" font-size="24" font-weight="700" fill="%s" text-anchor="middle">%s</text>
  <text x="%d" y="80" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
			cx, t.Accent, escapeXML(c.value),
			cx, fontAxis, t.Text, c.caption)
	}
	fmt.Fprintf(&b, `
  <text x="170" y="100" font-size="%d" fill="%s" text-anchor="middle">%s</text>`,
		fontAxis, t.Text, escapeXML(outsideCountsLine(o)))

	repos := o.TopRepos
	if len(repos) > maxOutsideRepoRows {
		repos = repos[:maxOutsideRepoRows]
	}
	rows := make([]barRow, len(repos))
	for i, r := range repos {
		rows[i] = barRow{name: outsideRepoName(r.NameWithOwner, p), value: r.Merged, label: compactInt(r.Merged)}
	}
	writeBarRows(&b, rows, 122, false, t)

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

// outsideCountsLine is the small line under the headline numbers. Three
// counts share one centered line at the axis font; when the full wording
// would run past the frame at the 0.6 em character estimate (only for counts
// far beyond real accounts), the repo count drops its "merged in" prefix.
func outsideCountsLine(o *github.OutsidePRs) string {
	counts := fmt.Sprintf("%s closed unmerged · %s open",
		compactInt(o.Closed), compactInt(o.Open))
	full := fmt.Sprintf("%s · merged in %s repos", counts, compactInt(o.MergedRepoCount))
	const maxWidth = 340 - 2*10 // frame width less a 10 px margin each side
	if float64(utf8.RuneCountInString(full))*fontAxis*0.6 <= maxWidth {
		return full
	}
	return fmt.Sprintf("%s · %s repos", counts, compactInt(o.MergedRepoCount))
}
