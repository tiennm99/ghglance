package github

import "time"

// Profile is the aggregate of data other packages render into cards.
type Profile struct {
	ID        string
	Login     string
	Name      string
	Company   string
	Location  string
	Website   string
	CreatedAt time.Time

	Followers int
	// RepoCount is how many repos survived the fetch filters, so it tracks
	// -include-forks / -include-private / -include-org-repos rather than
	// GitHub's public-only publicRepos count.
	RepoCount int

	// Totals for the stats card.
	TotalStars          int
	TotalCommits        int // last year, from contributionsCollection
	TotalCommitsAllTime int // sum across contributionYears
	TotalPRs            int
	TotalIssues         int
	TotalReviews        int
	// Last-year contribution counts, from contributionsCollection.
	TotalPRsLastYear    int
	TotalIssuesLastYear int
	TotalReviewsAllTime int // sum across contributionYears

	// Count of commits (last year, by this user) attributed to each repo's
	// languages by byte share, sorted desc. Populated by FetchProductive.
	CommitsByLanguage []LangStat

	// DailyContributions is the raw per-day contribution calendar covering
	// the most recent year, for the heatmap and the streak card.
	DailyContributions []DailyContribution

	// DailyContributionsAllTime concatenates contribution calendars across
	// every year the user has been active (user.contributionYears), for the
	// by-year and records cards.
	DailyContributionsAllTime []DailyContribution

	// TopRepos are the owned repos that survived the fetch filters, sorted
	// by stargazer count desc, populated by FetchProfile. Used by the
	// top-starred card.
	TopRepos []RepoInfo

	// SeedRepos are the repos where the user committed within the last
	// year, from commitContributionsByRepository over every contribution
	// window that ends inside that year. Used by FetchProductive so
	// commit-history probes land where there is signal instead of across the
	// long tail of empty owned repos. Ordered most recently active first, so
	// a -top-repos cap keeps current work.
	SeedRepos []RepoInfo

	// ContributionYears lists every calendar year the user has been active
	// on GitHub, newest first. Used by FetchContributionsAllTime to iterate
	// per-year contributionsCollection queries.
	ContributionYears []int

	// UTCOffsetLabel is the configured timezone rendered as "UTC±N.NN" for
	// display on time-based cards (e.g. "UTC+7.00" for Asia/Ho_Chi_Minh). Filled
	// by the CLI after loading -tz.
	UTCOffsetLabel string

	// WeekStart is the weekday used as row 0 on the heatmap and the punch
	// card, and the first day of a week for the best-week record. Defaults
	// to time.Sunday to match GitHub's own contribution calendar;
	// -start-of-week on the CLI can flip it to any other weekday without
	// touching the fetched data.
	WeekStart time.Weekday

	// LanguagesBySize sums linguist bytes per language across owned non-fork
	// repos, sorted desc. Forks are left out whatever -include-forks says:
	// their bytes are mostly upstream code.
	LanguagesBySize []LangStat

	// PunchCard counts last-year commits by weekday (index = time.Weekday)
	// and hour of day in the configured timezone. Filled by FetchProductive.
	PunchCard [7][24]int

	// TopCommitRepos are the repos the user committed to most in the last
	// year, sorted desc by commits, from the profile query's own
	// contributionsCollection window.
	TopCommitRepos []RepoCommits

	// RecentRepos counts sampled commits per repo over the last 12 weeks,
	// sorted desc by total. Filled by FetchProductive; private and hidden-org
	// repos are included, so a card must filter before printing a name.
	RecentRepos []RecentRepo

	// CommitsWithLanguage is how many sampled last-year commits were credited
	// to a language: the base of the CommitsByLanguage percentages.
	CommitsWithLanguage int

	// Outside summarizes the user's PRs to repos they don't own. Nil means
	// the fetch did not run or failed.
	Outside *OutsidePRs

	// HiddenOwners holds, lowercased, the orgs the user belongs to without
	// showing it publicly. Cards print their repos as "(hidden repo)", so a
	// membership GitHub keeps private stays private on the cards. Filled by
	// FetchOrgVisibility; read it through HidesOwner.
	HiddenOwners map[string]bool
	// ShownOwners, when non-nil, turns the mask into an allowlist: every
	// owner but the login and these lowercased logins is hidden.
	// FetchOrgVisibility sets it when the user's memberships cannot be read,
	// since any unknown owner might then be a hidden org.
	ShownOwners map[string]bool

	// memberOrgs is the token-visible org list FetchOrgVisibility read, kept
	// so the outside-PRs exclusions reuse it; orgsRead says it is set.
	memberOrgs []string
	orgsRead   bool
}

// RepoCommits pairs a repo with a commit count.
type RepoCommits struct {
	Repo    RepoInfo
	Commits int
}

// RecentRepo is one repo's sampled commits over the last 12 weeks.
type RecentRepo struct {
	Repo RepoInfo
	// Weeks holds rolling 7-day bins ending now, oldest first.
	Weeks [12]int
	Total int
	// Capped says the per-repo sample ended inside the 12 weeks, so Total is
	// a lower bound.
	Capped bool
}

// OutsidePRs holds last-year counts of the user's PRs to public repos outside
// their own namespaces. Each count dates PRs by its own event: Merged by
// merge, Closed (closed without merging) by close. Open is every PR still
// open, whatever its age.
type OutsidePRs struct {
	Merged int
	Closed int
	Open   int
	// TopRepos lists repos by merged PR count, desc.
	TopRepos []OutsideRepo
	// MergedRepoCount is how many distinct repos received the merged PRs.
	MergedRepoCount int
}

// OutsideRepo is one outside repo and how many of the user's PRs it merged.
type OutsideRepo struct {
	NameWithOwner string
	Merged        int
	Stars         int
	// PrimaryColor is the linguist colour of the repo's primary language.
	PrimaryColor string
}

// DailyContribution is a single day in the contributions calendar.
type DailyContribution struct {
	Date  time.Time
	Count int
}

// LangStat is one row in a language breakdown card. Value is repo count or
// commit count depending on which slice holds it.
type LangStat struct {
	Name  string
	Color string
	Value int64
}

// RepoInfo is the minimal repo summary used for downstream fetches. Owner is
// kept so the history query can target forks / repos belonging to other users.
type RepoInfo struct {
	Owner           string
	Name            string
	Stars           int
	IsPrivate       bool
	IsFork          bool
	PrimaryLanguage string
	PrimaryColor    string
	// Languages is the repo's language byte breakdown as reported by GitHub
	// linguist. Used to attribute each commit fractionally across all
	// languages the repo contains, rather than crediting only the primary.
	Languages []LangEdge
}

// LangEdge is a single entry in a repo's language-bytes breakdown.
type LangEdge struct {
	Name  string
	Color string
	Bytes int64
}

// repoNode is the GraphQL shape of one repository node; kept here because
// it's shared by the profile fetcher and the contribution-window fetcher.
type repoNode struct {
	Name           string `json:"name"`
	IsPrivate      bool   `json:"isPrivate"`
	IsFork         bool   `json:"isFork"`
	StargazerCount int    `json:"stargazerCount"`
	Owner          *struct {
		Login string `json:"login"`
	} `json:"owner"`
	PrimaryLanguage *struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	} `json:"primaryLanguage"`
	Languages struct {
		Edges []struct {
			Size int64 `json:"size"`
			Node struct {
				Name  string `json:"name"`
				Color string `json:"color"`
			} `json:"node"`
		} `json:"edges"`
	} `json:"languages"`
}

// toRepoInfo converts the GraphQL shape into our public RepoInfo, defaulting
// owner to the given login if the node omits it (profile query doesn't
// request owner since it's implicit on user.repositories).
func (r repoNode) toRepoInfo(defaultOwner string) RepoInfo {
	info := RepoInfo{
		Owner:     defaultOwner,
		Name:      r.Name,
		Stars:     r.StargazerCount,
		IsPrivate: r.IsPrivate,
		IsFork:    r.IsFork,
	}
	if r.Owner != nil {
		info.Owner = r.Owner.Login
	}
	if r.PrimaryLanguage != nil {
		info.PrimaryLanguage = r.PrimaryLanguage.Name
		info.PrimaryColor = r.PrimaryLanguage.Color
	}
	for _, e := range r.Languages.Edges {
		info.Languages = append(info.Languages, LangEdge{
			Name:  e.Node.Name,
			Color: e.Node.Color,
			Bytes: e.Size,
		})
	}
	return info
}
