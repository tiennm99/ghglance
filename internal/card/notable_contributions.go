package card

import (
	"sort"
	"strings"

	"github.com/tiennm99/ghglance/v3/internal/github"
	"github.com/tiennm99/ghglance/v3/internal/theme"
)

type notableContributionsCard struct{}

func (notableContributionsCard) Filename() string { return "notable-contributions.svg" }

// SVG lists the most-starred outside projects that merged the user's PRs in
// the last year.
func (notableContributionsCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	var b strings.Builder
	b.WriteString(header(t, "Notable Contributions", "last year"))
	if p.Outside == nil {
		writeEmpty(&b, "No data available.", t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}
	repos := notableRepos(p)
	if len(repos) == 0 {
		// Merged PRs to repos the list leaves out must not read as none, and
		// the wording must not hint that a repo was hidden.
		msg := "No merged outside PRs in the last year."
		if p.Outside.Merged > 0 {
			msg = "No starred projects to show."
		}
		writeEmpty(&b, msg, t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}

	rows := make([]barRow, len(repos))
	for i, r := range repos {
		rows[i] = barRow{color: r.PrimaryColor, name: r.NameWithOwner, value: r.Stars, label: starLabel(r.Stars)}
	}
	writeBarRows(&b, rows, 55, true, t)
	b.WriteString(footer)
	return []byte(b.String()), nil
}

// notableRepos returns the repos that merged the user's PRs, most stars first,
// ties by name. A repo of a hidden org is left out rather than masked: its
// star count could identify it. The profile's own list keeps its order.
func notableRepos(p *github.Profile) []github.OutsideRepo {
	var repos []github.OutsideRepo
	for _, r := range p.Outside.TopRepos {
		owner, _, _ := strings.Cut(r.NameWithOwner, "/")
		if r.Stars > 0 && !p.HidesOwner(owner) {
			repos = append(repos, r)
		}
	}
	sort.SliceStable(repos, func(i, j int) bool {
		if repos[i].Stars != repos[j].Stars {
			return repos[i].Stars > repos[j].Stars
		}
		return repos[i].NameWithOwner < repos[j].NameWithOwner
	})
	if len(repos) > maxTopRepoRows {
		repos = repos[:maxTopRepoRows]
	}
	return repos
}
