# Codebase Summary

## Layout

```
ghglance/
├── main.go                              # CLI entry point: parses flags, fixes the fetch settings, calls github.Collect → card.RenderAll
├── action.yml                           # GitHub Action metadata: inputs and the release image it runs
├── entrypoint.sh                        # Action runtime: maps INPUT_* env → CLI flags, commits the cards
├── Dockerfile                           # Multi-stage build of the Action image
├── scripts/test-entrypoint.sh           # Runs entrypoint.sh against local remotes; CI runs it in the image
├── scripts/is-newest-release.sh         # Tells release.yml whether a floating tag may move
├── go.mod                               # Module github.com/tiennm99/ghglance/v4; no external deps
├── internal/
│   ├── github/                          # GraphQL client + fetchers + models
│   │   ├── client.go                    # HTTP POST to /graphql, error decoding, retries
│   │   ├── stats.go                     # request count and rate-limit reading for the run summary
│   │   ├── history_batch.go             # commit history read 10 repos per request, halving on failure
│   │   ├── old_year_calendar.go         # calendar-only quarters of years before the last-year cutoff
│   │   ├── queries.go                   # the constant GraphQL queries
│   │   ├── model.go                     # Profile, RepoInfo, RecentRepo, OutsidePRs, LangStat, LangEdge, DailyContribution
│   │   ├── collect.go                   # Collect (the fetch sequence), UTCOffsetLabel, ParseWeekday
│   │   ├── profile.go                   # FetchProfile — user + owned repos + stats + calendar
│   │   ├── productive.go                # FetchProductive — last-year commit history → punch card + lang buckets + recent repos
│   │   ├── recent_repos.go              # weekly commit bins per repo, shared by both history walks
│   │   ├── contributions_all_time.go    # FetchContributionsAllTime — per-quarter loop → last-year seed list + daily series + commit and review totals
│   │   ├── orgs.go                      # FetchOrgVisibility — member vs public orgs, for masking hidden-org repos
│   │   ├── outside_prs.go               # FetchOutsidePRs, ParseOwnOwners — PR searches outside the user's own owners
│   │   └── *_test.go
│   ├── card/                            # SVG renderers; one file per card
│   │   ├── card.go                      # Card interface, RenderAll, allCards slice
│   │   ├── svg.go                       # frame, the four font sizes, header, writeIconRows, writeHeroes, escapeXML, truncate, formatInt
│   │   ├── bar_rows.go                  # writeBarRows (ranked lists), writeEmpty (no-data placeholder)
│   │   ├── periods.go                   # daily series grouped into days, weeks and months, and their peak
│   │   ├── donut_chart.go               # renderDonutCard — shared by the language cards
│   │   ├── icons.go                     # Octicon path strings
│   │   ├── <card>.go                    # one file per card
│   │   └── *_test.go
│   └── theme/
│       ├── theme.go                     # the dracula and alucard palettes
│       └── theme_test.go
├── .github/workflows/
│   ├── ci.yml                           # go mod tidy check, vet, build, test on push/PR
│   ├── release.yml                      # tests, GHCR image, GitHub release with generated notes, floating major tag
│   └── demo.yml                         # Renders every theme for the repo owner on push to main
├── docs/                                # This directory
└── demo/                                # Auto-generated gallery
    ├── README.md                         # Lightweight index (links only, zero images)
    └── <theme>/                          # Per-theme page: every SVG, two per row
                                          # (`output/` is gitignored; see demo/ for reference renders)
```

## Module responsibilities

### `internal/github`

All network I/O. Exposes a `*Client` whose main fetchers are below; every call takes a `context.Context` so pagination aborts cleanly on timeout or Ctrl-C:

| Fetcher | Input | Populates |
| --- | --- | --- |
| `FetchProfile(ctx, login, opts)` | username, visibility options | Profile basics, all-time totals, last-year commit, PR, issue and review counts, owned-repos aggregation, last-year daily calendar, `TopRepos` |
| `FetchContributionsAllTime(ctx, p, opts)` | Profile | `SeedRepos` (repos active in the last year), `DailyContributionsAllTime`, `TotalCommitsAllTime`, `TotalReviewsAllTime` |
| `FetchProductive(ctx, p, repos, loc, cap, dateBy)` | Profile + seed + tz + cap | `PunchCard`, `CommitsByLanguage`, `CommitsWithLanguage`, `RecentRepos`, from commits of the last year only |
| `FetchOutsidePRs(ctx, p, own, now)` | Profile + excluded owners | `Outside`, with each repo's merged count, stars and language colour |

`github.Collect` runs these, plus the org lookup and top commit repos, in the order and with the failure rules described in [system-architecture.md](./system-architecture.md#data-fetch-sequence). `Client.query` handles GitHub rate limits transparently — on a 429, a primary or secondary-limit 403, or a GraphQL `RATE_LIMITED` error inside a 200, it waits once for `Retry-After`, else `X-RateLimit-Reset` when the primary quota is spent, else 60 s, and retries; a wait over 5 minutes fails at once.

### `internal/card`

Pure rendering. Every card implements the `Card` interface:

```go
type Card interface {
    Filename() string
    SVG(*github.Profile, theme.Theme) ([]byte, error)
}
```

`RenderAll` iterates `allCards`, writes each to `<outDir>/<themeID>/<Filename>`.
The shared layout helpers and their geometry are described in
[design-guidelines.md](./design-guidelines.md).

### `internal/theme`

Static palette map (`-list-themes` prints the ids). Each theme gives the title, text, background, stroke, muted, accent and highlight colors, taken from the Dracula specification.

## Card ↔ data flow

```
profileQuery ─────► Profile.{identity, owned repos, totals, last-year calendar}
                                │
contributionYearQuery ─┬──► SeedRepos + DailyContributionsAllTime + TotalCommitsAllTime + TotalReviewsAllTime
                       │
                       └─ seed into ─►
                                │
commitHistoryQuery (paged to the year boundary) ──► PunchCard + CommitsByLanguage + CommitsWithLanguage + RecentRepos
                                │
outsidePRsQuery ──► Outside (counts, repos with stars and colour)
                                │
                                ▼
                          14 SVG files per theme
```

## Tests

Each package's tests sit beside the code they cover; the test names say what
they pin. A few are worth knowing about before changing code:

- `internal/card/card_test.go`: `TestRenderAll` renders every card,
  `TestCardsFitFrame` keeps every card inside 340 × 200 on an empty, a
  tiny and an adversarial profile, and `TestOnlyFourFontSizes` enforces the type scale.
- `internal/github`: the fetchers and the client's retry logic run against a
  fake GitHub transport (`fake_github_test.go`). The request-saving paths
  (batched history, calendar-only old years) are compared against their
  one-page-per-request reference by differential tests
  (`history_batch_test.go`, `old_year_calendar_test.go`).
- `internal/github/live_equivalence_test.go` (`-tags live`, needs a token)
  compares those paths on a real account, Profile and every rendered SVG,
  before a release.
- `main_test.go`: `TestEmbedsTZData` guards the blank `time/tzdata` import
  that lets `-tz` resolve names the host zoneinfo lacks.

No default test calls the real GitHub API.

## Naming conventions

- Go files use snake_case for multi-word names (`top_commit_repos.go`, `contributions_all_time.go`).
- Cards' `Filename()` returns a plain kebab-case name (`profile-details.svg`, `contributions-by-year.svg`, …). Embedders reference by name, so no numeric prefix is needed.
- Theme ids in snake_case.
