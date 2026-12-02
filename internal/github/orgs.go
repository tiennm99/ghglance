package github

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

// orgsGQL mirrors orgsQuery.
type orgsGQL struct {
	User *struct {
		Organizations struct {
			Nodes []struct {
				Login string `json:"login"`
			} `json:"nodes"`
		} `json:"organizations"`
	} `json:"user"`
}

// fetchMemberOrgs lists the orgs login belongs to, as far as the token can
// see: every membership with read:org on the user's own token, public ones
// otherwise.
func (c *Client) fetchMemberOrgs(ctx context.Context, login string) ([]string, error) {
	var resp orgsGQL
	if err := c.query(ctx, orgsQuery, map[string]any{"login": login}, &resp); err != nil {
		return nil, err
	}
	if resp.User == nil {
		return nil, errors.New("no user data")
	}
	orgs := make([]string, 0, len(resp.User.Organizations.Nodes))
	for _, n := range resp.User.Organizations.Nodes {
		orgs = append(orgs, n.Login)
	}
	return orgs, nil
}

// fetchPublicOrgs lists the orgs login shows publicly on their profile, from
// the REST list of a user's orgs: GitHub answers it with public memberships
// only, whoever the token belongs to, and GraphQL has no such filter. One
// page of 100 matches orgsQuery's ceiling.
func (c *Client) fetchPublicOrgs(ctx context.Context, login string) ([]string, error) {
	var resp []struct {
		Login string `json:"login"`
	}
	if err := c.restGet(ctx, "/users/"+url.PathEscape(login)+"/orgs?per_page=100", &resp); err != nil {
		return nil, err
	}
	orgs := make([]string, 0, len(resp))
	for _, o := range resp {
		orgs = append(orgs, o.Login)
	}
	return orgs, nil
}

// FetchOrgVisibility works out which repo owners the cards must not name: the
// orgs the user belongs to (token-visible) minus the ones they show publicly.
// It never fails. When the public list cannot be read, every member org is
// hidden; when the membership list cannot be read, every owner but the login
// and the public orgs is hidden. Either way a name the user chose to hide is
// never printed, at the cost of masking public names until the next run.
// The membership list is kept for the outside-PRs exclusions.
func (c *Client) FetchOrgVisibility(ctx context.Context, p *Profile) {
	members, mErr := c.fetchMemberOrgs(ctx, p.Login)
	public, pErr := c.fetchPublicOrgs(ctx, p.Login)
	p.HiddenOwners, p.ShownOwners = nil, nil
	switch {
	case mErr != nil:
		c.warn("org membership lookup: %v; repos are named only when owned by %s or an org it shows publicly", mErr, p.Login)
		if pErr != nil {
			c.warn("public org lookup: %v", pErr)
		}
		p.ShownOwners = lowerSet(public)
	case pErr != nil:
		c.warn("public org lookup: %v; repos of every org %s belongs to show as hidden", pErr, p.Login)
		p.HiddenOwners = lowerSet(members)
	default:
		shown := lowerSet(public)
		p.HiddenOwners = map[string]bool{}
		for k := range lowerSet(members) {
			if !shown[k] {
				p.HiddenOwners[k] = true
			}
		}
	}
	if mErr == nil {
		p.memberOrgs, p.orgsRead = members, true
	}
}

// HidesOwner reports whether the cards must mask repos owned by owner. The
// user's own login is never hidden.
func (p *Profile) HidesOwner(owner string) bool {
	if owner == "" || strings.EqualFold(owner, p.Login) {
		return false
	}
	k := strings.ToLower(owner)
	if p.ShownOwners != nil {
		return !p.ShownOwners[k]
	}
	return p.HiddenOwners[k]
}

// lowerSet returns the logins as a non-nil set of lowercased keys.
func lowerSet(logins []string) map[string]bool {
	s := make(map[string]bool, len(logins))
	for _, l := range logins {
		if l != "" {
			s[strings.ToLower(l)] = true
		}
	}
	return s
}
