package github

// profileQuery pulls everything needed for the profile, stats and languages
// cards in one round trip. Fork/private filtering is done client-side so one
// query handles all combinations of -include-forks / -include-private.
// $affiliations decides whether org-owned repos are in scope at all; repos the
// user only has read/write access to are dropped client-side via
// viewerPermission.
const profileQuery = `
query($login: String!, $after: String, $affiliations: [RepositoryAffiliation]) {
  user(login: $login) {
    id
    login
    name
    company
    location
    websiteUrl
    createdAt
    followers { totalCount }
    pullRequests { totalCount }
    issues { totalCount }
    contributionsCollection {
      contributionYears
      totalCommitContributions
      totalPullRequestReviewContributions
      contributionCalendar {
        weeks {
          contributionDays {
            contributionCount
            date
          }
        }
      }
    }
    repositories(
      first: 100
      after: $after
      ownerAffiliations: $affiliations
      orderBy: { field: STARGAZERS, direction: DESC }
    ) {
      totalCount
      pageInfo { hasNextPage endCursor }
      nodes {
        name
        owner { login }
        viewerPermission
        isPrivate
        isFork
        stargazerCount
        primaryLanguage { name color }
        languages(first: 20, orderBy: { field: SIZE, direction: DESC }) {
          edges {
            size
            node { name color }
          }
        }
      }
    }
  }
}`

// commitHistoryQuery fetches commit timestamps in the default branch of one
// repo, filtered to commits authored by the target user. Used to build the
// punch card and commits-by-language. Owner is a variable because seed repos
// may belong to other users (e.g. forks the user has contributed to).
//
// It deliberately passes no since: GitHub ends the walk at the first commit
// older than since, like git log --since, so history with out-of-order
// commit dates (merged or imported branches) loses newer commits behind an
// old one. FetchProductive filters by date and stops paging itself. Both
// dates come back so the caller can pick either without another query.
const commitHistoryQuery = `
query($owner: String!, $repo: String!, $userId: ID!, $after: String) {
  repository(owner: $owner, name: $repo) {
    defaultBranchRef {
      target {
        ... on Commit {
          history(first: 100, after: $after, author: { id: $userId }) {
            pageInfo { hasNextPage endCursor }
            nodes { committedDate authoredDate }
          }
        }
      }
    }
  }
}`

// contributionYearQuery fetches one window's contribution calendar plus the
// repos the user actually committed in it. The calendar feeds the all-time
// cards; commitContributionsByRepository feeds the seed list that drives
// commit-history probing.
const contributionYearQuery = `
query($login: String!, $from: DateTime!, $to: DateTime!) {
  user(login: $login) {
    contributionsCollection(from: $from, to: $to) {
      totalCommitContributions
      contributionCalendar {
        weeks {
          contributionDays {
            contributionCount
            date
          }
        }
      }
      commitContributionsByRepository(maxRepositories: 100) {
        repository {
          name
          owner { login }
          isPrivate
          isFork
          primaryLanguage { name color }
          languages(first: 20, orderBy: { field: SIZE, direction: DESC }) {
            edges {
              size
              node { name color }
            }
          }
        }
      }
    }
  }
}`

// viewerQuery names the account behind the token and probes whether the
// token can read any private repository, so the web server can refuse to
// publish data a token sees beyond the public view.
const viewerQuery = `query {
  viewer {
    login
    repositories(privacy: PRIVATE, ownerAffiliations: [OWNER, COLLABORATOR, ORGANIZATION_MEMBER], first: 1) {
      totalCount
    }
  }
}`

// topCommitReposQuery ranks the repos the user committed to over the default
// contributionsCollection window, the last year. Kept out of profileQuery:
// the field is slow, and only the profile fetch is fatal.
const topCommitReposQuery = `
query($login: String!) {
  user(login: $login) {
    contributionsCollection {
      commitContributionsByRepository(maxRepositories: 100) {
        contributions { totalCount }
        repository {
          name
          owner { login }
          isPrivate
          isFork
          primaryLanguage { name color }
        }
      }
    }
  }
}`

// orgsQuery lists the orgs the user belongs to, as far as the token can see:
// every membership with read:org on the user's own token, public ones
// otherwise. Kept out of profileQuery so a token that cannot read orgs costs
// a warning, not the whole run.
const orgsQuery = `
query($login: String!) {
  user(login: $login) {
    organizations(first: 100) { nodes { login } }
  }
}`

// outsidePRsQuery counts the user's PRs to repos outside their own owners in
// three searches, and pages the merged ones for the per-repo list; $counts is
// true only on the first page, so later pages run just the merged search. The search
// strings come from outsideSearchQueries. issueCount is the true total, not
// capped at the 1,000 nodes search will return.
const outsidePRsQuery = `
query($merged: String!, $closed: String!, $open: String!, $after: String, $counts: Boolean!) {
  closed: search(type: ISSUE, first: 1, query: $closed) @include(if: $counts) { issueCount }
  open: search(type: ISSUE, first: 1, query: $open) @include(if: $counts) { issueCount }
  merged: search(type: ISSUE, first: 100, after: $after, query: $merged) {
    issueCount
    pageInfo { hasNextPage endCursor }
    nodes {
      ... on PullRequest {
        repository { nameWithOwner }
      }
    }
  }
}`

// outsideForkPRsQuery pages one of the outside-PR searches with each PR's
// head owner, for FetchOutsideForkPRs: issueCount no longer gives the total
// once PRs are filtered by where they were opened from, so every node is read.
const outsideForkPRsQuery = `
query($q: String!, $after: String) {
  search(type: ISSUE, first: 100, after: $after, query: $q) {
    issueCount
    pageInfo { hasNextPage endCursor }
    nodes {
      ... on PullRequest {
        repository { nameWithOwner }
        headRepositoryOwner { login }
      }
    }
  }
}`
