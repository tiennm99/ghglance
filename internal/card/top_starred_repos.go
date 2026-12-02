package card

import (
	"strings"

	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
)

type topStarredReposCard struct{}

func (topStarredReposCard) Filename() string { return "top-starred-repos.svg" }

// maxTopRepoRows is how many repos we show: as many rows as fit the shared
// 340x200 frame at the stats card's 20 px pitch.
const maxTopRepoRows = 7

func (topStarredReposCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	repos := ownedNonForkRepos(p.TopRepos)
	if len(repos) > maxTopRepoRows {
		repos = repos[:maxTopRepoRows]
	}

	var b strings.Builder
	b.WriteString(header(340, 200, t.Background, t.Stroke, t.StrokeOpacity, t.Title, "Top Starred Repos"))
	if len(repos) == 0 {
		writeEmpty(&b, "No starred repos yet.", t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}

	// The card title already says "Top Starred Repos", so a per-row star
	// icon would just be noise; the value carries a small ★ instead.
	rows := make([]barRow, len(repos))
	for i, r := range repos {
		rows[i] = barRow{color: r.PrimaryColor, name: ownedRepoName(r, p), value: r.Stars, label: starLabel(r.Stars)}
	}
	writeBarRows(&b, rows, 55, true, t)
	b.WriteString(footer)
	return []byte(b.String()), nil
}

// starLabel prints a star count for the value column: as is below 1,000
// ("950 ★"), compact from there ("1.2k ★", "12k ★", "1.2M ★"), so the
// column never holds more than 6 characters.
func starLabel(n int) string {
	return compactInt(n) + " ★"
}

// ownedNonForkRepos filters out forks so the card highlights the user's own
// work. TopRepos is already sorted by stargazer count desc at fetch time, so
// we just skim the prefix.
func ownedNonForkRepos(repos []github.RepoInfo) []github.RepoInfo {
	out := make([]github.RepoInfo, 0, len(repos))
	for _, r := range repos {
		if r.IsFork {
			continue
		}
		if r.Stars <= 0 {
			continue
		}
		out = append(out, r)
	}
	return out
}
