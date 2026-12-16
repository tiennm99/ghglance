package card

import (
	"strings"

	"github.com/tiennm99/ghglance/v3/internal/github"
	"github.com/tiennm99/ghglance/v3/internal/theme"
)

type statsCard struct{}

func (statsCard) Filename() string { return "stats.svg" }

// SVG renders the headline counts as Octicon rows with the value on the right.
func (statsCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	rows := []iconRow{
		{iconCommit, "Commits (all time)", formatInt(p.TotalCommitsAllTime)},
		{iconCommit, "Commits (last year)", formatInt(p.TotalCommits)},
		{iconPR, "PRs", formatInt(p.TotalPRs)},
		{iconReview, "PR reviews (last year)", formatInt(p.TotalReviews)},
		{iconIssue, "Issues", formatInt(p.TotalIssues)},
		{iconStar, "Stars", formatInt(p.TotalStars)},
	}

	var b strings.Builder
	b.WriteString(header(t, "Stats", ""))
	writeIconRows(&b, rows, t)
	b.WriteString(footer)
	return []byte(b.String()), nil
}
