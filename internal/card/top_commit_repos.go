package card

import (
	"strings"

	"github.com/tiennm99/ghglance/v3/internal/github"
	"github.com/tiennm99/ghglance/v3/internal/theme"
)

type topCommitReposCard struct{}

func (topCommitReposCard) Filename() string { return "top-commit-repos.svg" }

// SVG lists the public repos the user committed to most in the last year.
// A repo outside the user's namespace shows its owner, so "golang/go" reads
// as a contribution rather than the user's own "go". Private repos and repos
// of orgs whose membership the user keeps hidden are left out, so every row
// names a repo a visitor can open.
func (topCommitReposCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	var repos []github.RepoCommits
	for _, rc := range p.TopCommitRepos {
		if !rc.Repo.IsPrivate && !p.HidesOwner(rc.Repo.Owner) {
			repos = append(repos, rc)
		}
	}
	if len(repos) > maxTopRepoRows {
		repos = repos[:maxTopRepoRows]
	}

	var b strings.Builder
	b.WriteString(header(t, "Top Repos by Commits", "public · last year"))
	if len(repos) == 0 {
		writeEmpty(&b, "No public commits in the last year.", t)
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

// hiddenRepoLabel stands in for the name of a repo owned by an org the user
// belongs to without showing it publicly: printing the name would reveal the
// membership GitHub keeps private. The count still shows.
const hiddenRepoLabel = "(hidden repo)"

// repoDisplayName is the bare name for the user's own repos and owner/name
// for everyone else's. Callers have already dropped private and hidden repos.
func repoDisplayName(r github.RepoInfo, p *github.Profile) string {
	if r.Owner == "" || strings.EqualFold(r.Owner, p.Login) {
		return r.Name
	}
	return r.Owner + "/" + r.Name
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
