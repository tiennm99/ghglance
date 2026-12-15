package github

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// OrgsToken is the own-owners entry that stands for every org the user is a
// member of, as far as the token can see.
const OrgsToken = "@orgs"

// DefaultOwnOwners is the own-owners setting the CLI, Action and web UI use
// when the caller sets none.
const DefaultOwnOwners = OrgsToken

// OwnOwners says which owners count as the user's own for the outside-PRs
// card. The user's login always does.
type OwnOwners struct {
	// Orgs adds every org the user is a member of.
	Orgs bool
	// Extra lists more owner logins.
	Extra []string
}

// ownerLogin matches a GitHub user or org login.
// Enterprise managed users carry an "_shortcode" suffix, hence the underscore.
var ownerLogin = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,44}$`)

// ParseOwnOwners reads a comma-separated owner list in which "@orgs" stands
// for the user's orgs. An empty string means the login alone.
func ParseOwnOwners(s string) (OwnOwners, error) {
	var o OwnOwners
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		switch {
		case f == "":
		case strings.EqualFold(f, OrgsToken):
			o.Orgs = true
		case ownerLogin.MatchString(f):
			o.Extra = append(o.Extra, f)
		default:
			return OwnOwners{}, fmt.Errorf("invalid owner %q in own-owners", f)
		}
	}
	return o, nil
}

// outsidePRsGQL mirrors outsidePRsQuery.
type outsidePRsGQL struct {
	Closed struct{ IssueCount int } `json:"closed"`
	Open   struct{ IssueCount int } `json:"open"`
	Merged struct {
		IssueCount int `json:"issueCount"`
		PageInfo   struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
		Nodes []struct {
			Repository *struct {
				NameWithOwner string `json:"nameWithOwner"`
			} `json:"repository"`
		} `json:"nodes"`
	} `json:"merged"`
}

// maxOutsidePages caps the merged-PR pages read for the per-repo list. Search
// returns at most 1,000 nodes, so more pages would come back empty.
const maxOutsidePages = 10

// resolveOwnOwners returns the owner logins to exclude: the login, any extras
// and, when asked, the user's orgs. The orgs come from FetchOrgVisibility when
// it ran, else from a lookup of their own. An org lookup failure is reported
// and the rest still applies, so the card overcounts rather than disappears.
func (c *Client) resolveOwnOwners(ctx context.Context, p *Profile, own OwnOwners) []string {
	login := p.Login
	owners := []string{login}
	if own.Orgs {
		orgs := p.memberOrgs
		if !p.orgsRead {
			var err error
			if orgs, err = c.fetchMemberOrgs(ctx, login); err != nil {
				c.warn("org lookup for the outside-PRs card: %v; counting only %s as own", err, login)
			}
		}
		owners = append(owners, orgs...)
	}
	owners = append(owners, own.Extra...)
	seen := map[string]bool{}
	out := owners[:0]
	for _, o := range owners {
		k := strings.ToLower(o)
		if o == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, o)
	}
	return out
}

// outsideSearchQueries builds the three search strings for PRs the login
// authored on public repos owned by none of owners, since the given day.
// is:public keeps private repo names off the card whatever the token reads.
func outsideSearchQueries(login string, owners []string, since time.Time) map[string]any {
	var b strings.Builder
	fmt.Fprintf(&b, "type:pr is:public author:%s", login)
	for _, o := range owners {
		fmt.Fprintf(&b, " -user:%s", o)
	}
	base := b.String()
	day := since.UTC().Format("2006-01-02")
	return map[string]any{
		"merged": base + " is:merged merged:>=" + day + " sort:created-desc",
		"closed": base + " is:closed is:unmerged closed:>=" + day,
		"open":   base + " is:open",
	}
}

// FetchOutsidePRs fills p.Outside with the last year of the user's PRs to
// public repos outside their own owners.
func (c *Client) FetchOutsidePRs(ctx context.Context, p *Profile, own OwnOwners, now time.Time) error {
	owners := c.resolveOwnOwners(ctx, p, own)
	vars := outsideSearchQueries(p.Login, owners, now.AddDate(-1, 0, 0))
	vars["counts"] = true

	out := &OutsidePRs{}
	byRepo := map[string]*OutsideRepo{}
	for page := 0; page < maxOutsidePages; page++ {
		var resp outsidePRsGQL
		if err := c.query(ctx, outsidePRsQuery, vars, &resp); err != nil {
			return err
		}
		if page == 0 {
			out.Merged = resp.Merged.IssueCount
			out.Closed = resp.Closed.IssueCount
			out.Open = resp.Open.IssueCount
		}
		for _, n := range resp.Merged.Nodes {
			if n.Repository == nil {
				continue
			}
			r := byRepo[n.Repository.NameWithOwner]
			if r == nil {
				r = &OutsideRepo{NameWithOwner: n.Repository.NameWithOwner}
				byRepo[r.NameWithOwner] = r
			}
			r.Merged++
		}
		if !resp.Merged.PageInfo.HasNextPage {
			break
		}
		if page == maxOutsidePages-1 {
			c.warn("outside PRs: %d merged, the per-repo list covers the first %d", out.Merged, maxOutsidePages*100)
			break
		}
		vars["after"] = resp.Merged.PageInfo.EndCursor
		vars["counts"] = false
	}

	out.TopRepos = sortedOutsideRepos(byRepo)
	out.MergedRepoCount = len(out.TopRepos)
	p.Outside = out
	return nil
}

// outsideForkPRsGQL mirrors outsideForkPRsQuery.
type outsideForkPRsGQL struct {
	Search struct {
		IssueCount int `json:"issueCount"`
		PageInfo   struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
		Nodes []struct {
			Repository *struct {
				NameWithOwner string `json:"nameWithOwner"`
			} `json:"repository"`
			HeadRepositoryOwner *struct {
				Login string `json:"login"`
			} `json:"headRepositoryOwner"`
		} `json:"nodes"`
	} `json:"search"`
}

// FetchOutsideForkPRs fills p.Outside like FetchOutsidePRs, but counts only
// PRs opened from a fork in the user's own profile: their head repository
// belongs to the login. A PR whose fork was since deleted has no head and is
// left out. Each of the three searches is paged to the end, since the count
// comes from the nodes; search returns at most 1,000 of them.
func (c *Client) FetchOutsideForkPRs(ctx context.Context, p *Profile, own OwnOwners, now time.Time) error {
	owners := c.resolveOwnOwners(ctx, p, own)
	queries := outsideSearchQueries(p.Login, owners, now.AddDate(-1, 0, 0))

	out := &OutsidePRs{FromForks: true}
	byRepo := map[string]*OutsideRepo{}
	for _, kind := range []string{"merged", "closed", "open"} {
		vars := map[string]any{"q": queries[kind]}
		for page := 0; ; page++ {
			var resp outsideForkPRsGQL
			if err := c.query(ctx, outsideForkPRsQuery, vars, &resp); err != nil {
				return err
			}
			for _, n := range resp.Search.Nodes {
				if n.Repository == nil || n.HeadRepositoryOwner == nil || !strings.EqualFold(n.HeadRepositoryOwner.Login, p.Login) {
					continue
				}
				switch kind {
				case "merged":
					out.Merged++
					r := byRepo[n.Repository.NameWithOwner]
					if r == nil {
						r = &OutsideRepo{NameWithOwner: n.Repository.NameWithOwner}
						byRepo[r.NameWithOwner] = r
					}
					r.Merged++
				case "closed":
					out.Closed++
				case "open":
					out.Open++
				}
			}
			if !resp.Search.PageInfo.HasNextPage {
				break
			}
			if page == maxOutsidePages-1 {
				c.warn("outside PRs from forks: %d %s PRs found, only the first %d were checked", resp.Search.IssueCount, kind, maxOutsidePages*100)
				break
			}
			vars["after"] = resp.Search.PageInfo.EndCursor
		}
	}

	out.TopRepos = sortedOutsideRepos(byRepo)
	out.MergedRepoCount = len(out.TopRepos)
	p.Outside = out
	return nil
}

// sortedOutsideRepos lists the repos by merged PRs, most first, ties by name.
func sortedOutsideRepos(byRepo map[string]*OutsideRepo) []OutsideRepo {
	var out []OutsideRepo
	for _, r := range byRepo {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Merged != b.Merged {
			return a.Merged > b.Merged
		}
		return a.NameWithOwner < b.NameWithOwner
	})
	return out
}
