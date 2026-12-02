package card

import (
	"strings"

	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
)

type topCommitReposCard struct{}

func (topCommitReposCard) Filename() string { return "top-commit-repos.svg" }

// SVG lists the repos the user committed to most in the last year. A repo
// outside the user's namespace shows its owner, so "golang/go" reads as a
// contribution rather than the user's own "go"; a private one shows only
// that it is private.
func (topCommitReposCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	repos := p.TopCommitRepos
	if len(repos) > maxTopRepoRows {
		repos = repos[:maxTopRepoRows]
	}

	var b strings.Builder
	b.WriteString(header(340, 200, t.Background, t.Stroke, t.StrokeOpacity, t.Title, "Top Repos by Commits (last year)"))
	if len(repos) == 0 {
		writeEmpty(&b, "No commits in the last year.", t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}

	rows := make([]barRow, len(repos))
	for i, rc := range repos {
		rows[i] = barRow{
			color: rc.Repo.PrimaryColor,
			name:  repoDisplayName(rc.Repo, p.Login),
			value: rc.Commits,
			label: formatInt(rc.Commits),
		}
	}
	writeBarRows(&b, rows, 55, true, t)
	b.WriteString(footer)
	return []byte(b.String()), nil
}

// privateRepoLabel stands in for a private repo's name. Commit-ranked lists
// surface whatever the user works on most, often private work, and the cards
// usually land on a public profile, so the name stays hidden; the count still
// shows.
const privateRepoLabel = "(private repo)"

// repoDisplayName is the bare name for the user's own repos, owner/name for
// everyone else's, and privateRepoLabel for any private repo.
func repoDisplayName(r github.RepoInfo, login string) string {
	if r.IsPrivate {
		return privateRepoLabel
	}
	if r.Owner == "" || strings.EqualFold(r.Owner, login) {
		return r.Name
	}
	return r.Owner + "/" + r.Name
}
