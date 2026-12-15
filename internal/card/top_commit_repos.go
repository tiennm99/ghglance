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
// contribution rather than the user's own "go"; a private one, or one owned
// by an org the user belongs to without showing it, shows only that it is
// masked. With PublicCommitReposOnly the card lists only repos whose name it
// can print: private repos were left out by the fetch, and repos of hidden
// orgs are left out here.
func (topCommitReposCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	repos := p.TopCommitRepos
	title, empty := "Top Repos by Commits (last year)", "No commits in the last year."
	if p.PublicCommitReposOnly {
		title, empty = "Top Public Repos by Commits (last year)", "No public commits in the last year."
		repos = nil
		for _, rc := range p.TopCommitRepos {
			if !rc.Repo.IsPrivate && !p.HidesOwner(rc.Repo.Owner) {
				repos = append(repos, rc)
			}
		}
	}
	if len(repos) > maxTopRepoRows {
		repos = repos[:maxTopRepoRows]
	}

	var b strings.Builder
	b.WriteString(header(340, 200, t.Background, t.Stroke, t.StrokeOpacity, t.Title, title))
	if len(repos) == 0 {
		writeEmpty(&b, empty, t)
		b.WriteString(footer)
		return []byte(b.String()), nil
	}

	rows := make([]barRow, len(repos))
	for i, rc := range repos {
		rows[i] = barRow{
			color: rc.Repo.PrimaryColor,
			name:  repoDisplayName(rc.Repo, p),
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

// hiddenRepoLabel stands in for the name of a repo owned by an org the user
// belongs to without showing it publicly: printing the name would reveal the
// membership GitHub keeps private. The count still shows.
const hiddenRepoLabel = "(hidden repo)"

// repoDisplayName is the bare name for the user's own repos, owner/name for
// everyone else's, privateRepoLabel for any private repo and hiddenRepoLabel
// for a repo of an org whose membership the user keeps hidden.
func repoDisplayName(r github.RepoInfo, p *github.Profile) string {
	if r.IsPrivate {
		return privateRepoLabel
	}
	if p.HidesOwner(r.Owner) {
		return hiddenRepoLabel
	}
	if r.Owner == "" || strings.EqualFold(r.Owner, p.Login) {
		return r.Name
	}
	return r.Owner + "/" + r.Name
}

// ownedRepoName is a repo's bare name, or hiddenRepoLabel when an org whose
// membership the user keeps hidden owns it. Lists of the user's own repos
// print private names on purpose, so only the owner is checked.
func ownedRepoName(r github.RepoInfo, p *github.Profile) string {
	if p.HidesOwner(r.Owner) {
		return hiddenRepoLabel
	}
	return r.Name
}

// outsideRepoName is an "owner/name" as the outside-PRs list prints it, or
// hiddenRepoLabel when the owner is an org whose membership the user keeps
// hidden.
func outsideRepoName(nameWithOwner string, p *github.Profile) string {
	owner, _, _ := strings.Cut(nameWithOwner, "/")
	if p.HidesOwner(owner) {
		return hiddenRepoLabel
	}
	return nameWithOwner
}
