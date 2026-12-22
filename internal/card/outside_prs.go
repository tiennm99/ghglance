package card

import (
	"fmt"
	"strings"

	"github.com/tiennm99/ghglance/v3/internal/github"
	"github.com/tiennm99/ghglance/v3/internal/theme"
)

type outsidePRsCard struct{}

func (outsidePRsCard) Filename() string { return "outside-prs.svg" }

// maxOutsideRepoRows fits under the headline numbers in the 200 px frame.
const maxOutsideRepoRows = 3

// SVG renders the user's PRs to public repos they don't own: merged count,
// merge rate and how many repos merged them as headline numbers, then the
// repos that merged the most.
func (outsidePRsCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	var b strings.Builder
	b.WriteString(header(t, "Outside PRs", "last year"))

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

	rate := hero{value: mergeRate(o.Merged, o.Closed), label: "Merge rate"}
	if decided := o.Merged + o.Closed; decided > 0 {
		rate.detail = compactInt(o.Merged) + " of " + compactInt(decided)
	}
	// The per-repo list reads only the newest merged PRs; when it stops short
	// of the merged count, the repo count covers just those.
	repoCount := hero{value: compactInt(o.MergedRepoCount), label: "Repos"}
	listed := 0
	for _, r := range o.TopRepos {
		listed += r.Merged
	}
	if listed < o.Merged {
		repoCount.detail = "in newest " + compactInt(listed)
	}
	writeHeroes(&b, []hero{
		{value: compactInt(o.Merged), label: "Merged"},
		rate,
		repoCount,
	}, heroYTop, t)

	repos := o.TopRepos
	if len(repos) > maxOutsideRepoRows {
		repos = repos[:maxOutsideRepoRows]
	}
	rows := make([]barRow, len(repos))
	for i, r := range repos {
		rows[i] = barRow{name: outsideRepoName(r.NameWithOwner, p), value: r.Merged, label: compactInt(r.Merged)}
	}
	writeBarRows(&b, rows, 132, false, t)

	b.WriteString(footer)
	return []byte(b.String()), nil
}

// mergeRate is merged / (merged + closed unmerged) as a whole percentage, or
// a dash when nothing was decided yet. Open PRs are still undecided.
func mergeRate(merged, closed int) string {
	if merged+closed == 0 {
		return "—"
	}
	return fmt.Sprintf("%d%%", (100*merged+(merged+closed)/2)/(merged+closed))
}
