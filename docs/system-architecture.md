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

No database, no cache, no background workers in CLI mode. Stateless CLI; Action runtime just sets environment variables + runs the binary. `-serve` switches the same binary into the long-running web UI described under [Web UI mode](#web-ui-mode).

A root `context.Context` is built in `main.go` with an overall deadline (`-timeout`, default 30m) and cancelled on `SIGINT`/`SIGTERM`. Every fetcher and HTTP request inherits it so a slow run aborts cleanly instead of draining the 6h Action budget.

## Data-fetch sequence

`github.Collect` owns this sequence; the CLI and every web UI job call it, so
the two paths cannot drift. Only the profile fetch is fatal; later stages
report through `CollectConfig.Warnf` and leave partial data. `Strict` makes
the all-time and commit-history stages fatal too, but not the org lookup or
the two one-card stages (top commit repos, outside PRs), which run first so a run that hits the
deadline during commit probing still has them. `StrictCardStages` makes those
two fatal as well; the CLI's `-strict` (Action `strict`) sets both, so a
strict run writes no partial card, while web jobs set `Strict` alone. The org
lookup never fails a run: it only masks more repo names.

```
github.Collect(ctx, client, login, cfg)
  │
  ▼
FetchProfile(ctx, login, opts)
  │  profileQuery × N pages (owned repos, STARGAZERS desc, 100/page)
  │  ownerAffiliations = [OWNER] (+ ORGANIZATION_MEMBER when
  │    opts.IncludeOrgRepos; non-ADMIN org repos dropped client-side)
  │  yields: Profile.{identity, stars, PRs, issues,
  │                   TopRepos, LanguagesBySize,
  │                   ContributionYears,
  │                   DailyContributions (last year),
  │                   TotalCommits (last year)}
  │
  ▼
FetchOrgVisibility(ctx, profile)
  │  orgsQuery × 1 (member orgs the token can see) + REST
  │    GET /users/{login}/orgs?per_page=100 × 1 (public memberships
  │    only, whatever the token)
  │  hidden = member − public; the list cards print "(hidden repo)"
  │    for their repos. Never fatal: if the public list fails every
  │    member org is hidden; if the member list fails every owner but
  │    the login and the public orgs is hidden
  │  yields: HiddenOwners / ShownOwners, plus the member list reused
  │    by FetchOutsidePRs
  │
  ▼
FetchTopCommitRepos(ctx, profile, opts)
  │  topCommitReposQuery × 1 (last-year commitContributionsByRepository,
  │    100 repos, filtered like the seed list; PublicCommitRepos also
  │    drops private repos, and the card drops hidden-org repos)
  │  yields: TopCommitRepos, PublicCommitReposOnly
  │
  ▼
FetchOutsidePRs(ctx, profile, cfg.OwnOwners, now)
  │  @orgs reuses FetchOrgVisibility's member list (no extra call;
  │    if that lookup failed, orgsQuery × 1 again, and a failure there
  │    warns and excludes only the login and the extras)
  │  outsidePRsQuery: three aliased `search` calls, each
  │    "type:pr is:public author:L -user:<own>…" + its date filter;
  │    issueCount is exact (not capped at 1,000); merged nodes paged
  │    100 at a time, ≤10 pages, for the per-repo list (the two
  │    count searches run on the first page only)
  │  yields: Outside.{Merged, Closed, Open, TopRepos}
  │  with cfg.OutsideFromForks, FetchOutsideForkPRs instead: the same
  │    three searches run one at a time through outsideForkPRsQuery,
  │    every page read (≤10 each), and only PRs whose head repository
  │    owner is the login are counted, so the totals come from nodes
  │
  ▼
FetchContributionsAllTime(ctx, profile, opts)
  │  contributionYearQuery × 4 quarters × len(ContributionYears)
  │  per quarter: totalCommitContributions +
  │            contributionCalendar.weeks +
  │            commitContributionsByRepository(maxRepositories: 100)
  │  quarters keep most windows under the 100-repo ceiling, which a
  │    year-wide window silently truncates at; a quarter that still
  │    saturates is re-queried per month for repos only (its days and
  │    totals are already folded in)
  │  shortcut when -top-repos is 0: years that end before now − 1y are
  │    read calendar-only (totals + days, no repo lists) through the same
  │    quarter windows, up to 8 years (32 windows) aliased in one request.
  │    The windows stay quarters because GitHub's day counts depend on the
  │    window asked: a whole-year window moves a few contributions
  │    between days. Their repo lists could only add seeds the
  │    cutoff drops; with a seed cap they would also break ties, so a cap
  │    turns the shortcut off. A year whose days are not exactly
  │    1 Jan–31 Dec, or whose request fails even alone, falls back to its
  │    quarters
  │  yields: SeedRepos (deduped, most recently active first, and only
  │            repos whose latest window ends within the last year:
  │            older ones cannot hold a last-year commit, so they are
  │            not probed),
  │          DailyContributionsAllTime,
  │          TotalCommitsAllTime
  │
  ▼
FetchProductive(ctx, profile, seeds, loc, commitsPerRepo)  // commitsPerRepo 0 = no cap
  │  seeds = SeedRepos, or with -top-repos N (cfg.TopRepos; 0 = no cap)
  │    the N most recently active seed repos
  │  one page per repo per round, up to 10 repos aliased in one request
  │    (historyBatchQuery); a repo stops paging at the first page with no
  │    last-year commit. A failed batch is resent in halves down to one
  │    repo per request (commitHistoryQuery); NOT_FOUND on an alias skips
  │    the repo; any other alias error re-asks that repo alone. Language
  │    votes are folded at the end in seed order. No since argument: GitHub
  │    ends the walk at the first older commit, which loses newer
  │    commits behind it in merged or imported history
  │  per commit: t = committedDate (authoredDate with -author-date) in loc; skipped if before yearAgo
  │              PunchCard[t.Weekday][t.Hour]++  + language votes
  │  yields: PunchCard, CommitsByLanguage
  │
  ▼
card.RenderAll(profile, theme, outDir)  ×  len(themes)   // caller's step
```

## GraphQL queries

All queries live in `internal/github/queries.go`.

| Query | Purpose | Cost estimate |
| --- | --- | --- |
| `profileQuery` | Profile identity + totals + owned repos + last-year calendar | 1–10 calls (100 repos/page × ≤10 pages safety cap) |
| `contributionYearQuery` | Per-quarter calendar + seed list | 4 calls per year that ends within the last year (every year with `-top-repos`), +3 per saturated quarter |
| `oldYearCalendarQuery` | Calendar and commit total of the quarters of years before the cutoff | 1 call per 8 old years |
| `historyBatchQuery` / `commitHistoryQuery` | Authored commits on default branch, read back to the last-year boundary | per round, 1 call per 10 repos still paging; one page is 100 commits, plus one boundary page for a repo with older history; repos idle for a year are not seeds |
| `topCommitReposQuery` | Last-year commits per repo for the top-commit-repos card | 1 call |
| `orgsQuery` | Orgs the user belongs to, for the hidden-membership mask and the outside-PRs exclusions | 1 call (a 2nd only if the first failed and `own_owners` includes `@orgs`) |
| REST `GET /users/{login}/orgs` | The user's public org memberships, for the hidden-membership mask | 1 REST call (core rate limit, not GraphQL points) |
| `outsidePRsQuery` | Three PR searches outside the user's own owners | 1 call per 100 merged outside PRs in the last year (usually 1); pages after the first run only the merged search |
| `outsideForkPRsQuery` | One outside-PR search with each PR's head owner, with `outside_prs_from_forks` (replaces `outsidePRsQuery`) | 1 call per 100 PRs in each of the merged, closed-unmerged and open searches (at least 3) |

Typical run (8 active years, 30 repos active in the last year, avg 50
last-year commits each):
- profile: 1 call
- all-time: 1 call for the 6 old years + 2 × 4 quarters = 9 calls
- commit history: 3 calls (30 repos, 10 per request)
- org lookup, top commit repos and outside PRs: 3-4 calls
- **≈ 17 GraphQL calls, 1 REST call**

Heavy run (9 active years, 100+ repos active in the last year, about 15,000
last-year commits, `commits_per_repo: 0`): **41 calls in about 1 m 30 s**,
measured, against 225 calls in about 3 m 10 s with one page per request. The CLI prints the real request count, the fetch time
and GitHub's rate-limit reading on one line after every fetch.

`commits_per_repo` caps last-year commits only; at `0`, a repo's cost still
ends one page past the year boundary rather than at its first commit.

## Attribution model

Language attribution for the "most commit language" card is **byte-weighted**:

```
for each repo R:
    total_bytes = Σ R.languages[*].bytes   // precomputed once per repo
    for each commit C in R:
        for each (lang, bytes) in R.languages:
            commits_by_lang[lang] += scaleFactor × bytes / total_bytes
```

Implementation in `internal/github/productive.go:attributeCommit`. The per-repo byte total is hoisted out of the commit loop so the hot path doesn't re-sum language edges for every commit. `scaleFactor = 10_000` preserves fractional precision in int64 storage — percentages rendered in the card are unaffected by magnitude.

Known distortion: linguist excludes prose types (Markdown, AsciiDoc, reST) from byte counts. Blog-style repos with 95% Markdown and 5% JS still attribute all commits to JS. Future fix: per-commit REST file classification via `-accurate-languages` (see roadmap).

## SVG generation

Each card produces a self-contained SVG with:
- Card frame (rounded rect, theme background, theme stroke + opacity)
- Title (top-left, theme title color)
- Content layer (chart elements, text, legend)

Shared primitives:
- `renderDonutCard(title, stats, theme)` — pie slices via polar arc math + legend with color swatches and whole percentages (top 7 entries, rest collapse into "Other"). Single-slice case (one language at 100%) renders as two concentric `<circle>` elements instead of an arc, since SVG's `A` command from point P back to P draws nothing.
- `renderHeatmap(title, days, weekStart, theme)` — 53-week calendar as two stacked halves with a 5-bucket intensity ramp synthesised from `theme.Background → theme.Accent` (empty days get a faint tint, never the bare background) and the window's total in the right gutter
- `writeBarRows(rows, y0, withDots, theme)` — ranked-list rows (name, proportional bar, value). Top-starred and top-commit-repos pass `withDots` for their language dots; outside-PRs does not, since its dots would all share the accent color
- Contributions-by-year has no Y axis: each bar prints its own value, so bars scale against the tallest one across the full card width

Chart-geometry invariants:
- `header()` picks the largest title font in [11, 15] px at which the string fits in `width − 24` at a 0.6 char-width estimate, so long titles like `Punch Card (last year, UTC+12:45)` still fit the frame.

## Theme model

`theme.Theme` is a pure-data struct — no methods. Cards pull `t.Background`, `t.Text`, `t.Title`, `t.Accent`, `t.Muted`, `t.Stroke`, `t.StrokeOpacity`. The 65 palettes live in a map keyed by snake_case ID.

Light themes (`default`, `github`, `nord_bright`, etc.) use `StrokeOpacity: 1` with a visible stroke color; dark themes often use `StrokeOpacity: 0` or a stroke that blends into the background.

## Failure modes

| Fault | Behavior |
| --- | --- |
| Empty `-user` | Exit 2, usage printed |
| Unknown theme | Exit 2, suggests `-list-themes` |
| HTTP 502, 503, 504 or a network error | Resent up to twice (2 s, then 4 s apart) with a warning each time; a third failure is the stage's error |
| GraphQL 4xx/5xx | Error wrapped with HTTP status and truncated (UTF-8-safe) body |
| Rate limit (429, primary or secondary 403, GraphQL `RATE_LIMITED`) | Wait once for `Retry-After`, else `X-RateLimit-Reset` when remaining=0, else 60 s, then retry; a wait over 5 min fails at once |
| Contribution window (quarter or month) returns nil user | Skipped; other windows still contribute, and after the loop an "all-time totals are partial" error names the missing windows: a warning in the CLI and Action, fatal for web jobs (`Strict`) |
| `FetchProductive`: a seed repo is `NOT_FOUND` (deleted or renamed since it was listed) | Skipped; the walk goes on and one warning gives the count, without names, since run logs may be public |
| `FetchProductive`: any other error | Warn to stderr and render the repos walked so far; fatal under `Strict` |
| Org membership lookup fails | Warn, even under `Strict`; the list cards name only repos of the login and its public orgs (others print "(hidden repo)"), and the outside-PRs exclusions retry the lookup once, then fall back to the login and explicit `own_owners`, so that card may overcount |
| Public org lookup (REST) fails | Warn, even under `Strict`; repos of every org the user belongs to print "(hidden repo)" |
| Outside-PR search or top-commit-repos fetch fails | Warn, even under `Strict`; that card renders its empty state. Fatal under `StrictCardStages` (the CLI's `-strict`) |
| Any warning in a GitHub Actions run | Also printed as a `::warning::` annotation; a fatal error as `::error::`. Under `-strict` the step exits 1 before `entrypoint.sh` commits, so the last complete cards stay |
| Unknown timezone | Warn to stderr; fall back to UTC. The binary embeds Go's IANA database (`time/tzdata`), so names the host lacks, such as the legacy `Asia/Saigon` on GitHub runners, still resolve |
| Overall timeout (`-timeout`) or Ctrl-C | `ctx` cancels in-flight requests; partial data may render |
| User with 0 commits | Card renders "No data available" |

## Web UI mode

`ghglance -serve :8080` runs `internal/web` (stdlib `net/http`,
`html/template`, `embed`; vanilla JS, no build step) instead of the one-shot
CLI path. It is for quickly viewing cards, not hosting them: the user page
inlines each card as a `data:` URI and no route serves a card by URL, so
cards cannot be linked to or embedded in Markdown.

```
POST /auth/start ─► validate ─► rate limit ─┬─ pasted token ─► Queue (below), never revoked
                                            └─ pending sign-in (state, PKCE verifier; memory, 10 min)
                 ─► 302 github.com/login/oauth/authorize (scope from ticks, state, S256 challenge)
GET /auth/callback ─► state == cookie, single use ─► POST /login/oauth/access_token
                   ─► narrow options to granted scopes (wider than ticked: revoke, refuse)
                   ─► Queue (dedup per user) ─► -workers goroutines
                                                   │  token owner check, cooldown
                                                   ▼
                       github.Collect ─► Store.Publish (every theme)
                                                   │
GET /u/{user} ◄── meta.json + os.Root card reads, inlined as data: URIs
job ends (sign-in token only) ─► DELETE api.github.com/applications/{client_id}/token
```

- **Storage.** `<data>/<user>` (lowercased login) is a symlink into
  `<data>/.gen/<user>-<nanos>/`, which holds `<theme>/<card>.svg` plus
  `meta.json` (generated time, options, `public`/`private` scope; never the
  token). Publish renders into a fresh generation directory, then renames a
  new symlink over the old one, so a reader sees the old set or the new set,
  never a partial one. Startup sweeps generations no link points at.
  Sets older than `-retention` (default `24h`) are deleted at startup and
  hourly; a store mutex keeps that removal from racing a republish.
- **Path safety.** Logins are checked against GitHub's rule (alphanumerics
  and single hyphens, 1–39 chars) and themes and card names against the
  registered lists before any path is built; reads go through `os.Root`.
- **Jobs.** In-process queue, at most one queued or running job per target
  user and at most 3 queued or running jobs per submitter, `-workers`
  concurrent, `-timeout` each, capacity 64. `SIGTERM` stops the
  HTTP server, cancels running jobs and drops queued ones; nothing is
  published mid-render.
- **Tokens.** The server has no GitHub token of its own: every job runs on
  the visitor's token, from their sign-in or pasted into the form's
  collapsed "Or use your own token" section. A non-empty pasted token
  (charset-checked like a sign-in token, which rules out header injection)
  takes precedence in `/auth/start` whichever button sent the form, and is
  queued straight away instead of starting a sign-in. GitHub folds every private
  contribution a token can see into totals and calendars, so repo filters
  alone cannot keep cards public. Each job first identifies its token
  (`viewer` query: login, a one-repo `privacy: PRIVATE` probe, and a
  classic token's `X-OAuth-Scopes`). Signed in as the target login, the job
  keeps the ticked scope and skips the cooldown; as anyone else it is
  refused if private-capable, otherwise forced to public scope under the
  cooldown. The rules are the same for both kinds of token. The token
  lives only on the job and is cleared when it ends; it is never logged,
  written to disk or echoed into the form. Only sign-in tokens are
  revoked; a pasted token belongs to the visitor.
- **Sign in with GitHub** (`internal/web/oauth.go`). OAuth App web flow,
  configuration required even though visitors may paste a token instead: `-serve` exits at startup unless `-oauth-client-id`,
  `-oauth-client-secret` and `-public-url` are all set. Scopes come from
  the ticked options (`read:user`; `repo` for private; `read:org` on top
  for org repos). `/auth/start` parks the validated submission under a
  256-bit random `state` (10-minute TTL, 1,000 entries max, at most 3
  per client key: a further start is refused, while a browser starting
  again replaces its own earlier sign-in) and binds it to
  the browser with an `HttpOnly`, `SameSite=Lax` cookie on `/`, named
  `__Host-ghglance_oauth` and `Secure` when the public URL is https so a
  sibling subdomain cannot plant it (plain `ghglance_oauth` over http, a
  weaker binding). The callback compares state and cookie in constant time,
  consumes the entry, exchanges the code with the PKCE verifier (15 s
  timeout), drops options whose scope GitHub did not grant, revokes and
  refuses a token carrying scopes the ticks did not ask for (GitHub folds
  earlier grants into new tokens), and hands the token to the queue. The
  worker revokes it before it reports the job finished; `Stop` revokes the
  tokens of queued jobs it drops, and a callback whose job is not queued
  revokes at once. Revocation is best effort and logs only the status.
  GitHub endpoints come from `OAuthConfig.WebURL`/`APIURL`, so tests run
  against `httptest`. The page CSP adds GitHub's origin to `form-action`,
  since browsers check a form submission's redirect against it.
- **Partial fetches.** The web path runs `github.Collect` with `Strict`, so
  a failed all-time or commit-history stage fails the job, and a job whose
  deadline passed is failed even if the fetch returned. The CLI keeps
  rendering partial data with warnings.
- **HTTP hardening.** Strict CSP on pages, with `img-src 'self' data:` for
  the inlined cards (an SVG loaded through `<img>` runs no scripts and
  fetches nothing, and stays isolated from the page and the other cards),
  `nosniff`, 16 KiB form limit, `http.CrossOriginProtection` on the
  POSTs, per-client token bucket (burst 5, +1 per 2 min) keyed by IPv4
  address or IPv6 /64, capped at 10,000 tracked clients.

## Extension points

- **New card**: implement `Card` interface, add to `allCards` in `card.go`.
- **New theme**: add entry to `themes` map in `theme.go`.
- **New fetcher mode** (e.g., REST per-commit): add a new method on `*Client`, call from `github.Collect`, wire to new `Profile` fields.
