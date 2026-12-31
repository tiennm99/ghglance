# System Architecture

## Runtime shape

One process, three phases: **flag parsing → data fetch → SVG render**.

```
┌───────────┐   ┌──────────────────┐   ┌─────────────────┐   ┌──────────────┐
│ flag / env│──►│  internal/github │──►│  internal/card  │──►│  output/*.svg│
│  parsing  │   │(GraphQL + 1 REST)│   │  (pure render)  │   │   per theme  │
└───────────┘   └──────────────────┘   └─────────────────┘   └──────────────┘
                         ▲                       ▲
                         │                       │
                    api.github.com        internal/theme
```

No database, no cache, no background workers. The Action runtime
(`entrypoint.sh`) maps its inputs to flags, runs the binary once and, unless
`commit_changes` is off, commits the cards.

The user-facing knobs are the CLI flags in `main.go`. Everything else that
shapes the numbers is fixed there, in the `github.CollectConfig` literal and
the constants below it: the fetch deadline (30 m), the per-repo commit cap
(500), author dates for commit bucketing, forks and private repos included,
org repos left out of the owned-repo aggregates, `@orgs` as the outside-PRs
exclusion, public repos only on the top-repos-by-commits card, and strict
mode. `internal/github` still accepts other values for some of these; the
pipeline below describes the one `main.go` runs.

The root `context.Context` carries that deadline and is cancelled on
`SIGINT`/`SIGTERM`. Every fetcher and HTTP request inherits it, so a slow run
aborts cleanly instead of draining the Action's job budget.

## Data-fetch sequence

`github.Collect` owns this sequence. The CLI runs it strict: any failed stage
(profile, top commit repos, outside PRs, all-time contributions, commit
history) returns an error, the binary exits 1 and writes no cards, so a
partial fetch never replaces the cards of a complete run. The org lookup is
the one exception: it never fails a run, it only masks more repo names.

```
github.Collect(ctx, client, login, cfg)
  │
  ▼
FetchProfile(ctx, login, opts)
  │  profileQuery × N pages (owned repos, STARGAZERS desc, 100/page)
  │  ownerAffiliations = [OWNER]: org repos do not count toward stars,
  │    repo count or languages by size
  │  yields: Profile.{identity, stars, PRs, issues,
  │                   TopRepos, LanguagesBySize,
  │                   ContributionYears,
  │                   DailyContributions (last year),
  │                   TotalCommits, TotalPRsLastYear,
  │                   TotalIssuesLastYear, TotalReviews (last year)}
  │
  ▼
FetchOrgVisibility(ctx, profile)
  │  orgsQuery × 1 (member orgs the token can see) + REST
  │    GET /users/{login}/orgs?per_page=100 × 1 (public memberships
  │    only, whatever the token)
  │  hidden = member − public. Never fatal: if the public list fails every
  │    member org is hidden; if the member list fails every owner but
  │    the login and the public orgs is hidden
  │  yields: HiddenOwners / ShownOwners, plus the member list reused
  │    by FetchOutsidePRs
  │
  ▼
FetchTopCommitRepos(ctx, profile, opts)
  │  topCommitReposQuery × 1 (last-year commitContributionsByRepository,
  │    100 repos, private repos dropped; the card then drops repos of
  │    hidden orgs)
  │  yields: TopCommitRepos
  │
  ▼
FetchOutsidePRs(ctx, profile, @orgs, now)
  │  @orgs reuses FetchOrgVisibility's member list (no extra call;
  │    if that lookup failed, orgsQuery × 1 again, and a failure there
  │    warns and excludes only the login)
  │  outsidePRsQuery: three aliased `search` calls, each
  │    "type:pr is:public author:L -user:<own>…" + its date filter;
  │    issueCount is exact (not capped at 1,000); merged nodes paged
  │    100 at a time, ≤10 pages, for the per-repo list (the two
  │    count searches run on the first page only). Each merged node carries
  │    its repo's star count and primary-language colour
  │  yields: Outside.{Merged, Closed, Open, MergedRepoCount, TopRepos}
  │
  ▼
FetchContributionsAllTime(ctx, profile, opts)
  │  contributionYearQuery × 4 quarters for each year that ends within the
  │    last year
  │  per quarter: totalCommitContributions +
  │            totalPullRequestReviewContributions +
  │            contributionCalendar.weeks +
  │            commitContributionsByRepository(maxRepositories: 100)
  │  quarters keep most windows under the 100-repo ceiling, which a
  │    year-wide window silently truncates at; a quarter that still
  │    saturates is re-queried per month for repos only (its days and
  │    totals are already folded in)
  │  years that end before now − 1y are read calendar-only (totals + days,
  │    no repo lists) through the same quarter windows, up to 8 years
  │    (32 windows) aliased in one request (oldYearCalendarQuery). The
  │    windows stay quarters because GitHub's day counts depend on the
  │    window asked: a whole-year window moves a few contributions between
  │    days. A year whose days are not exactly 1 Jan–31 Dec, or whose
  │    request fails even alone, falls back to its quarters
  │  a window that returns no user is skipped, and the stage then fails
  │    with "all-time totals are partial", naming the missing windows
  │  yields: SeedRepos (deduped, most recently active first, and only
  │            repos whose latest window ends within the last year),
  │          DailyContributionsAllTime,
  │          TotalCommitsAllTime,
  │          TotalReviewsAllTime
  │
  ▼
FetchProductive(ctx, profile, SeedRepos, loc, 500, AuthorDate)
  │  one page per repo per round, up to 10 repos aliased in one request
  │    (historyBatchQuery); a repo stops paging at the first page with no
  │    last-year commit or at 500 sampled commits. A failed batch is resent
  │    in halves down to one repo per request (commitHistoryQuery);
  │    NOT_FOUND on an alias skips the repo; any other alias error re-asks
  │    that repo alone. Language votes are folded at the end in seed order.
  │    No since argument: GitHub ends the walk at the first older commit,
  │    which loses newer commits behind it in merged or imported history
  │  per commit: t = authoredDate in loc; skipped if before yearAgo
  │              PunchCard[t.Weekday][t.Hour]++  + language votes
  │              + the repo's weekly bin (12 rolling 7-day bins ending now)
  │  yields: PunchCard, CommitsByLanguage, CommitsWithLanguage, RecentRepos
  │
  ▼
card.RenderAll(profile, theme, outDir)  ×  len(themes)   // main.go's step
```

## GraphQL queries

Constant queries live in `internal/github/queries.go`; the batched ones are
built by `historyBatchQuery` (`history_batch.go`) and `oldYearCalendarQuery`
(`old_year_calendar.go`).

| Query | Purpose | Cost estimate |
| --- | --- | --- |
| `profileQuery` | Profile identity + totals + owned repos + last-year calendar | 1–10 calls (100 repos/page × ≤10 pages safety cap, with a warning past it); the totals and calendar are asked for on the first page only |
| `contributionYearQuery` | Per-quarter calendar, commit and review totals + seed list | 4 calls per year that ends within the last year, +3 per saturated quarter |
| `oldYearCalendarQuery` | Calendar, commit total and review total of the quarters of years before the cutoff | 1 call per 8 old years |
| `historyBatchQuery` / `commitHistoryQuery` | Authored commits on default branch, read back to the last-year boundary | per round, 1 call per 10 repos still paging; one page is 100 commits, plus one boundary page for a repo with older history; repos idle for a year are not seeds |
| `topCommitReposQuery` | Last-year commits per repo for the top-commit-repos card | 1 call |
| `orgsQuery` | Orgs the user belongs to, for the hidden-membership mask and the outside-PRs exclusions | 1 call (a 2nd only if the first failed) |
| REST `GET /users/{login}/orgs` | The user's public org memberships, for the hidden-membership mask | 1 REST call (core rate limit, not GraphQL points) |
| `outsidePRsQuery` | Three PR searches outside the user's own owners, with the stars and language colour of each merged PR's repo | 1 call per 100 merged outside PRs in the last year (usually 1); pages after the first run only the merged search |

Typical run (8 active years, 30 repos active in the last year, avg 50
last-year commits each):
- profile: 1 call
- all-time: 1 call for the 6 old years + 2 × 4 quarters = 9 calls
- commit history: 3 calls (30 repos, 10 per request)
- org lookup, top commit repos and outside PRs: 3-4 calls
- **≈ 17 GraphQL calls, 1 REST call**

The CLI prints the real request count, the fetch time and GitHub's
rate-limit reading on one line after every fetch.

## Attribution model

Language attribution for the "Languages by Commits" card is **byte-weighted**. The user-facing explanation of every count is [attribution.md](./attribution.md); this section is the implementation view:

```
for each repo R:
    total_bytes = Σ R.languages[*].bytes   // precomputed once per repo
    for each commit C in R:
        for each (lang, bytes) in R.languages:
            commits_by_lang[lang] += scaleFactor × bytes / total_bytes
```

Implementation in `internal/github/productive.go:attributeCommit`. The per-repo byte total is hoisted out of the commit loop so the hot path doesn't re-sum language edges for every commit. `scaleFactor = 10_000` preserves fractional precision in int64 storage — percentages rendered in the card are unaffected by magnitude.

Known distortion: linguist excludes prose types (Markdown, AsciiDoc, reST) from byte counts. Blog-style repos with 95% Markdown and 5% JS still attribute all commits to JS. ghglance accepts this; see the roadmap's out-of-scope table.

## SVG generation

Each card produces a self-contained 340 × 200 SVG. `header(t, title, note)`
in `internal/card/svg.go` opens it, draws the frame, the title on the left
and an optional note right-aligned on the same baseline; `footer` closes it.
The layout helpers every card builds on (`writeIconRows`, `writeHeroes`,
`writeBarRows`, `writeEmpty`, `renderDonutCard`, `renderHeatmap`) and their
geometry are described in [design-guidelines.md](./design-guidelines.md).

## Theme model

`theme.Theme` is a pure-data struct with no methods. The two palettes, `dracula`
and `alucard`, are in a map in `internal/theme/theme.go`, and `design-guidelines.md`
says which field draws what.

## Failure modes

Exit 2 is a usage error, found before any request; exit 1 is a fetch or
render failure. A failed fetch writes no card; a render failure stops at the
failing theme, after the earlier themes were written. In the Action,
`entrypoint.sh` stops on any non-zero exit before committing, so the last
committed cards stay.

| Fault | Behavior |
| --- | --- |
| Empty `-user` | Exit 2, usage printed |
| Empty token | Exit 2; the GraphQL API refuses anonymous requests |
| Unknown theme | Exit 2, lists the theme ids |
| Unknown timezone | Exit 2. The binary embeds Go's IANA database (`time/tzdata`), so names the host lacks, such as the legacy `Asia/Saigon` on GitHub runners, still resolve |
| Invalid `-start-of-week` | Exit 2 |
| HTTP 500, 502, 503, 504, a "Something went wrong while executing your query" error inside a 200, or a network error | Resent up to twice (2 s, then 4 s apart) with a warning each time; a third failure is the stage's error |
| GraphQL 4xx/5xx | Error wrapped with HTTP status and truncated (UTF-8-safe) body |
| Rate limit (429, primary or secondary 403, GraphQL `RATE_LIMITED`) | Wait once for `Retry-After`, else `X-RateLimit-Reset` when remaining=0, else 60 s, then retry; a wait over 5 min, or a limit still there after the wait, fails at once, and a batch is not split and resent |
| Any fetch stage fails, including a contribution window with no user | Exit 1 with the stage's error |
| `FetchProductive`: a seed repo is `NOT_FOUND` (deleted or renamed since it was listed) | Skipped; the walk goes on and one warning gives the count, without names, since run logs may be public |
| Org membership lookup fails | Warn only; the list cards treat every org but the public ones as hidden, and the outside-PRs exclusions retry the lookup once, then fall back to the login alone, so that card may overcount |
| Public org lookup (REST) fails | Warn only; every org the user belongs to is treated as hidden |
| Any warning or fatal error, a bad option included, in a GitHub Actions run | Also printed as a `::warning::` or `::error::` annotation |
| Fetch deadline (30 m) or Ctrl-C | `ctx` cancels in-flight requests; the interrupted stage fails the run |
| User with no data for a card | That card renders its `writeEmpty` placeholder |

## Extension points

- **New card**: implement `Card` interface, add to `allCards` in `card.go`.
- **New theme**: see `BACKLOG.md` for when; add an entry to the `themes` map in `theme.go`.
- **New fetcher**: add a new method on `*Client`, call from `github.Collect`, wire to new `Profile` fields.
