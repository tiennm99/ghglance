# Codebase Summary

## Layout

```
ghglance/
├── main.go                              # CLI entry point; parses flags, calls github.Collect → card.RenderAll, or web.Run for -serve
├── action.yml                           # GitHub Action metadata
├── entrypoint.sh                        # Action runtime; maps INPUT_* env → CLI flags
├── Dockerfile                           # Multi-stage build for the Action and web UI image
├── compose.yml                          # Runs the -serve web UI (Coolify or plain Docker)
├── .env.example                         # OAuth App settings compose.yml requires
├── go.mod                               # Module declaration; no external deps
├── internal/
│   ├── github/                          # GraphQL client + fetchers + models
│   │   ├── client.go                    # HTTP POST to /graphql, error decoding, retries
│   │   ├── stats.go                     # request count and rate-limit reading for the run summary
│   │   ├── history_batch.go             # commit history read 10 repos per request, halving on failure
│   │   ├── old_year_calendar.go         # calendar-only quarters of years before the last-year cutoff
│   │   ├── queries.go                   # profileQuery, commitHistoryQuery, contributionYearQuery, topCommitReposQuery, orgsQuery, outsidePRsQuery
│   │   ├── model.go                     # Profile, RepoInfo, LangStat, LangEdge, DailyContribution
│   │   ├── collect.go                   # Collect (fetch sequence for CLI + web), TokenInfo, UTCOffsetLabel, ParseWeekday
│   │   ├── profile.go                   # FetchProfile — user + owned repos + stats + calendar
│   │   ├── productive.go                # FetchProductive — last-year commit history → punch card + lang buckets
│   │   ├── contributions_all_time.go    # FetchContributionsAllTime — per-quarter loop → last-year seed list + daily series
│   │   ├── outside_prs.go               # FetchOutsidePRs, ParseOwnOwners — PR searches outside the user's own owners
│   │   └── *_test.go                    # see "Test coverage"
│   ├── card/                            # SVG renderers; one file per card
│   │   ├── card.go                      # Card interface, RenderAll, allCards slice
│   │   ├── svg.go                       # escapeXML, formatInt, truncate, header (auto-fit title), footer
│   │   ├── icons.go                     # Octicon path strings
│   │   ├── profile.go                   # profile-details
│   │   ├── most_commit_language.go      # most-commit-language (languages by commits)
│   │   ├── stats.go                     # stats
│   │   ├── contributions_heatmap.go     # contributions-heatmap (two half-year grids, quartile shades, year total; row 0 = Profile.WeekStart)
│   │   ├── contributions_by_year.go     # contributions-by-year bar chart
│   │   ├── streak.go                    # streak (current/longest/active days since the first contribution)
│   │   ├── top_starred_repos.go         # top-starred-repos bar list
│   │   ├── records.go                   # records: contribution records (best day, week and month)
│   │   ├── outside_prs.go               # outside-prs
│   │   ├── punch_card.go                # punch-card (weekday × hour, busiest-slot caption)
│   │   ├── top_commit_repos.go          # top-commit-repos bar list
│   │   ├── languages_by_size.go         # languages-by-size
│   │   ├── bar_rows.go                  # writeBarRows — ranked-list rows shared by the bar-list cards; language dots optional
│   │   ├── donut_chart.go               # renderDonutCard — shared by language cards
│   │   └── *_test.go                    # see "Test coverage"
│   ├── theme/
│   │   ├── theme.go                     # 65-palette map ported from github-profile-summary-cards
│   │   └── theme_test.go                # theme data tests
│   └── web/                             # Optional -serve web UI (stdlib net/http + html/template + embed)
│       ├── server.go                    # Config, Run, routes, page rendering, security headers
│       ├── oauth.go                     # "Sign in with GitHub" OAuth App flow, PKCE, token revocation
│       ├── jobs.go                      # In-process job queue and workers
│       ├── store.go                     # On-disk card sets, atomic publish, expiry
│       ├── ratelimit.go                 # Per-client token bucket
│       ├── validate.go                  # Login/theme/card checks, form parsing
│       ├── templates/                   # HTML pages (embedded)
│       ├── static/                      # CSS, JS, favicon (embedded)
│       └── *_test.go                    # see "Test coverage"
├── .github/workflows/
│   ├── ci.yml                           # go vet + go test on push/PR
│   ├── release.yml                      # GHCR image + cross-platform binaries on tag
│   └── demo.yml                         # Renders every theme for the repo owner on push to main
├── docs/                                # This directory
└── demo/                                # Auto-generated gallery
    ├── README.md                         # Lightweight index (links only, zero images)
    └── <theme>/                          # Per-theme page: every SVG, two per row
                                          # (`output/` is entirely gitignored; see demo/ for reference renders)
```

## Module responsibilities

### `internal/github`

All network I/O. Exposes a `*Client` whose main fetchers are below; every call takes a `context.Context` so pagination aborts cleanly on timeout or Ctrl-C:

| Fetcher | Input | Populates |
| --- | --- | --- |
| `FetchProfile(ctx, login, opts)` | username, visibility flags | Profile basics, totals, owned-repos aggregation, last-year daily calendar, `TopRepos` |
| `FetchContributionsAllTime(ctx, p, opts)` | Profile | `SeedRepos` (repos active in the last year), `DailyContributionsAllTime`, `TotalCommitsAllTime` |
| `FetchProductive(ctx, p, repos, loc, cap)` | Profile + seed + tz + cap | `PunchCard`, `CommitsByLanguage`, from commits of the last year only |

Call order in `github.Collect` (used by the CLI and every web job): Profile → AllTime → Productive. `Collect` also applies the optional `-top-repos` cap to the seed list before `FetchProductive`; only a profile failure is fatal unless `CollectConfig.Strict` is set (the web path sets it). `Client.query` handles GitHub rate limits transparently — on a 429, a primary or secondary-limit 403, or a GraphQL `RATE_LIMITED` error inside a 200, it waits once for `Retry-After`, else `X-RateLimit-Reset` when the primary quota is spent, else 60 s, and retries; a wait over 5 minutes fails at once.

### `internal/card`

Pure rendering. Every card implements the `Card` interface:

```go
type Card interface {
    Filename() string
    SVG(*github.Profile, theme.Theme) ([]byte, error)
}
```

`RenderAll` iterates `allCards`, writes each to `<outDir>/<themeID>/<Filename>`.

Shared helpers:
- `renderDonutCard` — language donut + legend with whole percentages (used by the language cards)
- `renderHeatmap` — 7×N calendar grid with `mixHex`-derived intensity ramp
- `mixHex` / `parseHex` — `#rrggbb` blending (used by heatmap and by-year for peak-vs-dim bars)
- `writeBarRows` — ranked-list rows (used by the bar-list cards)
- `header`, `footer` — SVG chrome

### `internal/theme`

Static map of 65 themes. Each theme specifies title/text/background/stroke/accent/muted plus `StrokeOpacity` for correct light-theme borders.

### `internal/web`

Optional HTTP UI started by `-serve`: GitHub sign-in or a pasted visitor token, an in-process job queue that calls `github.Collect` and `card.RenderAll`, and an on-disk card store whose pages inline the cards. Routes, storage, token handling and hardening are described in [system-architecture.md#web-ui-mode](./system-architecture.md#web-ui-mode).

## Card ↔ data flow

```
profileQuery ─────► Profile.{identity, owned repos, totals, last-year calendar}
                                │
contributionYearQuery ─┬──► SeedRepos + DailyContributionsAllTime + TotalCommitsAllTime
                       │
                       └─ seed into ─►
                                │
commitHistoryQuery (paged to the year boundary) ──► PunchCard + CommitsByLanguage
                                │
                                ▼
                          12 SVG files per theme
```

## Test coverage

- `internal/card/card_test.go` — `TestRenderAll` checks that every card filename it lists renders as a valid SVG; XML escape through real render pipeline; `formatInt` cases; `TestDonutSingleSlice` / `TestDonutEmpty` (donut edge cases); `TestCardsFitFrame` (renders every card against an adversarial profile and asserts text + coordinates stay in the 340×200 frame); `TestFitTitleFontSize` (pins the auto-shrink table for the longest real titles); `TestYearLabelsDoNotOverlap` (by-year axis labels). `TestStatsLabels` and `TestOutsidePRsLayout` pin the stats row labels and the outside-PRs headline, counts line and dotless repo list; `TestOutsidePRsEmptyState` the zero-PR placeholder. `TestHeatmapZeroDaysAreNotHoles` and `TestHeatmapLayout` keep empty days off the background colour, month labels clear of the title and the year total in the gutter; `TestPunchCardPeakCaption`, `TestByYearMinimumBar`, `TestDonutOtherUsesMuted` and `TestEmptyStatesShareWriteEmpty` cover the busiest-slot caption, the minimum bar height, the "Other" slice colour and the shared empty state.
- `main_test.go` — `TestEmbedsTZData` guards the blank `time/tzdata` import that lets `-tz` resolve names the host zoneinfo lacks.
- `internal/card/weekday_start_test.go` — `TestPadToWeekGridRotatesByWeekStart` (leading pad matches configured start day), `TestPunchCardRowsRespectWeekStart` (punch-card row order rotates with `WeekStart`), `TestRenderHeatmapLabelsRespectWeekStart` (heatmap row labels rotate accordingly), `TestRenderHeatmapMonthLabelsSkipPaddedCells`.
- `internal/card/records_test.go` — each records helper (peak day, week and month) and the records card on a full and an empty profile, including that the removed rows stay off; `TestRecordsRowsFitBesideLabels` keeps the date note and count clear of the labels.
- `internal/card/streak_test.go` — the active-days denominator counted from the first contribution, the rounded percentage, `streakRange` forms within the column budget, and the detail line's `Text` colour.
- `internal/github/profile_test.go` — `sortLangStats` ordering and tiebreak.
- `internal/github/collect_test.go` — `TestUTCOffsetLabel` covers UTC, Asia/Saigon, half-hour (Kolkata), quarter-hour (Kathmandu) zones. `TestParseWeekday` covers the `-start-of-week` input parsing. `TestScopesIncludeRepo` covers reading a classic token's `X-OAuth-Scopes` as private-capable.
- `internal/github/commit_cap_test.go` — `reachedCommitCap`, the per-repo commit sampling limit.
- `internal/github/contribution_scope_test.go` — quarter and month contribution windows (full year, current year clamped to now, future year, months covering a quarter exactly) and owner affiliations.
- `internal/github/fake_github_test.go` — the fake GitHub transport the fetcher tests below run against.
- `internal/github/client_test.go` — `Client.query` rate-limit retries (429, primary and secondary 403, GraphQL `RATE_LIMITED`), failing fast past the 5-minute wait, one retry only, context cancellation, and UTF-8-safe truncation.
- `internal/github/profile_fetch_test.go` — `FetchProfile` repo pagination and filtering, login casing, and a missing user.
- `internal/github/productive_fetch_test.go` — commit attribution, `FetchProductive` pagination and commit cap, out-of-order commit dates and the stop at the first page with no last-year commit, and language totals kept when a later repo fails.
- `internal/github/contributions_fetch_test.go` — `FetchContributionsAllTime` month fallback for a saturated quarter, the month ceiling warning, windows without user data, and dropping seed repos with no window in the last year. These tests pin `Client.now` so their fixed years stay inside the window.
- `internal/github/collect_fetch_test.go` — `Collect` top-repos cap, strict stage failures, and partial profiles with warnings.
- `internal/github/history_batch_test.go` — batched history against the one-repo-per-request walk on random accounts (caps, both date modes, missing repos, failed and odd batches), the same fatal error, request counts and halving.
- `internal/github/old_year_calendar_test.go` — calendar-only old years against the quarter loop (totals, days, seed set, fallbacks after a short answer or a failed request), request counts and the whole-year check.
- `internal/github/live_equivalence_test.go` (`-tags live`, needs a token) — old/new/old on a real account, comparing the Profile and every rendered SVG.
- `internal/github/reliability_test.go` — resends after 502/503/504 and cut-short replies (GraphQL and REST) and giving up after three tries, request and rate-limit stats shared by client copies, skipping a `NOT_FOUND` seed repo without naming it, stopping on other GraphQL errors, author-date versus commit-date bucketing, and `StrictCardStages`.
- `internal/theme/theme_test.go` — theme data.
- `internal/web/web_test.go` — validation, form parsing, store publish/sweep/expiry and path safety, queue dedup and token-owner rules, handlers, rate limiter and client keys. A fake `Fetcher` stands in for GitHub.
- `internal/web/oauth_test.go` — the sign-in flow against a fake GitHub OAuth server (`httptest.NewServer`): scopes, state and cookie checks, expiry, the pending-sign-in caps, scope downgrades and wider grants, and token revocation.
- `internal/web/pasted_token_test.go` — pasted-token precedence, foreign accounts, never echoing the token, and no revocation on shutdown.

No test calls the real GitHub API: the github fetchers and client retry logic are tested against a fake GitHub transport, only live API behaviour is checked by hand (`-token` + local build), and internal/web tests use `httptest` with fakes.

## Naming conventions

- Go files use snake_case for multi-word names (`top_commit_repos.go`, `contributions_all_time.go`).
- Cards' `Filename()` returns a plain kebab-case name (`profile-details.svg`, `contributions-by-year.svg`, …). Embedders reference by name, so no numeric prefix is needed.
- Themes in snake_case to match upstream (`github_dark`, `nord_bright`).
