# ghglance

> Generate SVG cards summarizing a GitHub user's profile — written in Go.

[![Marketplace](https://img.shields.io/badge/Marketplace-ghglance-2f81f7?logo=github)](https://github.com/marketplace/actions/ghglance)
[![Release](https://img.shields.io/github/v/release/tiennm99/ghglance?color=blue)](https://github.com/tiennm99/ghglance/releases/latest)
[![License](https://img.shields.io/github/license/tiennm99/ghglance?color=green)](./LICENSE)

`ghglance` is a single-binary CLI (and a GitHub Action wrapping it) that fetches
data for a GitHub user and writes a themed set of SVGs you can embed in your
profile README. The same binary can also [run as a web UI](#run-the-web-ui)
where anyone submits a username and gets the cards back.

Marketplace listing: **[ghglance](https://github.com/marketplace/actions/ghglance)** · Source: [`tiennm99/ghglance`](https://github.com/tiennm99/ghglance)

Cards rendered:

| # | Card | What it shows |
| --- | --- | --- |
| 1 | Profile details | Login (Name) title + Octicon-labelled rows for company, location, link, join date (with age), followers, repo count |
| 2 | Stats | Commits (lifetime and last year), PRs, PR reviews (last year), issues, stars |
| 3 | Languages by code size | Donut + legend: linguist bytes per language across your own non-fork repos |
| 4 | Languages by commits (last year) | Donut + legend: last-year commits byte-weighted across each repo's language breakdown |
| 5 | Contributions heatmap | The last year's calendar as two stacked half-years of 7-row weeks, with the calendar's total beside it; shades split at the quartiles of your active days, as GitHub's calendar does |
| 6 | Contributions by year | One bar per active year with its total printed above it, peak year highlighted |
| 7 | Top repos by commits (last year) | The 7 repos you committed to most, with counts; other people's repos show their owner, private repos show as "(private repo)", and repos of orgs whose membership you keep private show as "(hidden repo)". With `public_commit_repos`, titled "Top Public Repos by Commits" and lists public repos only |
| 8 | Top starred repos | Top 7 owned non-fork repos by ⭐, language dot + proportional bar; lists private repo names when `include_private` is on and the token can read them; with `include_org_repos`, repos of orgs whose membership you keep private show as "(hidden repo)" |
| 9 | Outside PRs (last year) | Your PRs to public repos you don't own: merged and merge rate, then the closed-unmerged and still-open counts and how many repos merged them, and the repos that merged the most (an org whose membership you keep private shows as "(hidden repo)"). See [`own_owners`](#outside-prs); `outside_prs_from_forks` counts only PRs opened from a fork in your profile |
| 10 | Streak | Current streak, longest streak, and active days out of the days since your first contribution, with date ranges |
| 11 | Punch card (last year) | Weekday × hour grid of commits, dot area proportional to count, with the busiest slot named under it |
| 12 | Contribution records | Personal bests: best day, best week and best month |

Upgrading from v1? See [Upgrading from v1](#upgrading-from-v1): v2 removed
eight cards and a few rows.

## Preview — dracula theme

Live render against the author's profile, committed by [`.github/workflows/demo.yml`](./.github/workflows/demo.yml) on every push to `main`. Rendered with `start_of_week: monday` so the heatmap and punch-card rows start on Mon, and `include_org_repos` on so repos under the author's orgs count toward the repo and language totals. The other 64 themes are in the [**demo gallery**](./demo).

<p align="center">
<img src="./demo/dracula/profile-details.svg" alt="profile-details" />
<img src="./demo/dracula/stats.svg" alt="stats" />
</p>

<p align="center">
<img src="./demo/dracula/languages-by-size.svg" alt="languages-by-size" />
<img src="./demo/dracula/most-commit-language.svg" alt="most-commit-language" />
</p>

<p align="center">
<img src="./demo/dracula/contributions-heatmap.svg" alt="contributions-heatmap" />
<img src="./demo/dracula/contributions-by-year.svg" alt="contributions-by-year" />
</p>

<p align="center">
<img src="./demo/dracula/top-commit-repos.svg" alt="top-commit-repos" />
<img src="./demo/dracula/top-starred-repos.svg" alt="top-starred-repos" />
</p>

<p align="center">
<img src="./demo/dracula/outside-prs.svg" alt="outside-prs" />
<img src="./demo/dracula/streak.svg" alt="streak" />
</p>

<p align="center">
<img src="./demo/dracula/punch-card.svg" alt="punch-card" />
<img src="./demo/dracula/records.svg" alt="records" />
</p>

## In the wild

- [**tiennm99/tiennm99**](https://github.com/tiennm99/tiennm99) — author's profile README, refreshed daily via `tiennm99/ghglance`. Two cards per line, light and dark themes.

## Use as a GitHub Action (recommended)

Drop this in `.github/workflows/ghglance.yml` in your **profile repo** (the one
named after your username):

```yaml
name: ghglance

on:
  schedule:
    - cron: "0 0 * * *" # daily
  workflow_dispatch:

permissions:
  contents: write

jobs:
  cards:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v5
      - uses: tiennm99/ghglance@v2
        with:
          user: ${{ github.repository_owner }}
          token: ${{ secrets.GHGLANCE_TOKEN }}   # classic PAT with read:user + repo
          themes: dracula,github_dark,tokyonight
          tz: Asia/Ho_Chi_Minh
          include_forks: "true"
          include_private: "true"
          include_org_repos: "false"  # "true" also counts org repos you administer (token needs read:org)
          own_owners: "@orgs"  # outside-PRs card: your orgs' repos are not outside (token needs read:org to see private memberships)
          public_commit_repos: "false"  # "true" lists only public repos on the top-repos-by-commits card
          outside_prs_from_forks: "false"  # "true" counts only outside PRs opened from a fork in your profile
          timeout: "30m"  # fetch deadline; raise it for very large accounts with commits_per_repo: "0"
          strict: "true"  # a failed fetch fails the step and keeps the last complete cards
          author_date: "false"  # "true" dates commits by when they were written, not when they last landed
          commit_changes: "true"
```

Then embed the cards in your `README.md`:

```md
![profile-details](./output/dracula/profile-details.svg)
![stats](./output/dracula/stats.svg)
![languages-by-size](./output/dracula/languages-by-size.svg)
![most-commit-language](./output/dracula/most-commit-language.svg)
![contributions-heatmap](./output/dracula/contributions-heatmap.svg)
![contributions-by-year](./output/dracula/contributions-by-year.svg)
![top-commit-repos](./output/dracula/top-commit-repos.svg)
![top-starred-repos](./output/dracula/top-starred-repos.svg)
![outside-prs](./output/dracula/outside-prs.svg)
![streak](./output/dracula/streak.svg)
![punch-card](./output/dracula/punch-card.svg)
![records](./output/dracula/records.svg)
```

That is every card in the [table above](#ghglance); each run writes all of
them.

To match the viewer's GitHub light or dark mode, render one light and one dark
theme (for example `themes: github,github_dark`) and embed each card with
`<picture>`:

```html
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./output/github_dark/stats.svg">
  <img src="./output/github/stats.svg" alt="stats">
</picture>
```

For a borderless page, put two cards per centred line instead of in a
markdown table, which GitHub draws with cell borders. Wrapping a card in a link
makes it clickable; replace `<login>` with your username:

```html
<p align="center">
<a href="https://github.com/<login>?tab=repositories"><img src="./output/dracula/top-commit-repos.svg" alt="top-commit-repos"></a>
<a href="https://github.com/<login>?tab=repositories&amp;sort=stargazers"><img src="./output/dracula/top-starred-repos.svg" alt="top-starred-repos"></a>
</p>
```

For outside PRs, link a search for your merged PRs that leaves out your own
repos and orgs (`-user:<org>` once per org):
`https://github.com/search?q=is%3Apr+is%3Amerged+author%3A<login>+-user%3A<login>&type=pullrequests`.
The `<a>` can wrap a `<picture>` the same way.

To keep a long page short, fold the later lines under `<details>`:

```html
<details>
<summary>More stats</summary>
<p align="center">
<img src="./output/dracula/punch-card.svg" alt="punch-card">
<img src="./output/dracula/records.svg" alt="records">
</p>
</details>
```

### Action inputs

| Input              | Default                          | Description                                                             |
| ------------------ | -------------------------------- | ----------------------------------------------------------------------- |
| `user`             | —                                | GitHub username (required)                                              |
| `token`            | `${{ github.token }}`            | PAT with `read:user` + `repo` for private repo stats                    |
| `out`              | `output`                         | Output directory                                                        |
| `themes`           | `dracula`                        | Comma-separated theme ids, or `all`                                     |
| `tz`               | `UTC`                            | IANA timezone for the punch card's commit hours |
| `start_of_week`    | `sunday`                         | First day of week for heatmap and punch-card rows and the best-week record (`sunday`…`saturday`) |
| `top_repos`        | `0`                              | Optional cap on seed repos probed for last-year commit history, keeping the most recently active ones (`0` = unlimited) |
| `commits_per_repo` | `500`                            | Max last-year commits sampled per repo, `0` = every commit from the last year |
| `timeout`          | `30m`                            | Overall fetch deadline as a Go duration, `0` = no limit; the job's `timeout-minutes` still caps the run |
| `strict`           | `false`                          | Fail the step instead of writing cards when any fetch stage fails, so a partial fetch never replaces (or commits over) the last complete cards |
| `author_date`      | `false`                          | Date commits on the punch card and most-commit-language card by author date instead of commit date; off by default because it changes both cards |
| `include_forks`    | `true`                           | Include forked repos in stats and commit probing                        |
| `include_private`  | `true`                           | Include private repos in repo lists, stars, languages and commit sampling (requires PAT with `repo` scope; silently no-op otherwise). Contribution totals reflect whatever the token can read; see [Tokens & permissions](#tokens--permissions) |
| `include_org_repos`| `false`                          | Count org-owned repos you administer toward stars, repo count, languages, top-starred (needs `read:org`) |
| `own_owners`       | `@orgs`                          | Owners whose repos are not outside on the outside-PRs card, comma-separated; `@orgs` = your orgs the token can see, empty = only `user`. See [Outside PRs](#outside-prs) |
| `public_commit_repos` | `false`                       | List only public repos on the top-repos-by-commits card, titled "Top Public Repos by Commits"; repos of orgs whose membership you keep private are left out too |
| `outside_prs_from_forks` | `false`                    | Count only outside PRs opened from a fork in your profile; PRs from other branches or deleted forks are left out. See [Outside PRs](#outside-prs) |
| `commit_changes`   | `false`                          | Commit generated cards back to the repo                                 |
| `commit_message`   | `chore: update ghglance cards`    | Commit message                                                          |
| `commit_branch`    | *(current ref)*                  | Target branch for auto-commit                                           |
| `author_name`      | `github-actions[bot]`            | Commit author                                                           |
| `author_email`     | `…@users.noreply.github.com`     | Commit email                                                            |

## Use as a CLI

```sh
go install github.com/tiennm99/ghglance/v2@latest
```

Or build from source:

```sh
git clone https://github.com/tiennm99/ghglance
cd ghglance
go build -o ghglance .
```

Then:

```sh
export GITHUB_TOKEN=ghp_xxx
ghglance -user tiennm99 -themes dracula,github_dark -tz Asia/Ho_Chi_Minh -out output
```

Add `-include-org-repos` to also count org-owned repos you administer:

```sh
ghglance -user tiennm99 -themes dracula -include-org-repos -out output
```

Add `-own-owners` to name more owners whose repos the outside-PRs card should
not count, such as a second account:

```sh
ghglance -user tiennm99 -themes dracula -own-owners "@orgs,my-alt-account" -out output
```

Add `-public-commit-repos` to list only public repos on the top-repos-by-commits
card, and `-outside-prs-from-forks` to count only outside PRs opened from a fork
in your profile:

```sh
ghglance -user tiennm99 -themes dracula -public-commit-repos -outside-prs-from-forks -out output
```

Add `-strict` to get no cards rather than partial ones when a fetch stage
fails, and `-author-date` to place commits on the punch card by when they were
written rather than when they last landed (a rebase or squash merge moves the
commit date, not the author date):

```sh
ghglance -user tiennm99 -themes dracula -strict -author-date -out output
```

| Flag                | Default         | Description                                                            |
| ------------------- | --------------- | ---------------------------------------------------------------------- |
| `-user`             | *(required)*    | GitHub username                                                        |
| `-token`            | `$GITHUB_TOKEN` | Personal access token (not used by `-serve`)                           |
| `-out`              | `output`        | Output directory (`<out>/<theme>/…svg`)                                |
| `-themes`           | `dracula`       | Comma-separated theme ids, or `all`                                    |
| `-tz`               | `Local`         | IANA timezone for the punch card's commit hours |
| `-start-of-week`    | `sunday`        | First day of week for heatmap and punch-card rows and the best-week record (`sunday`…`saturday`) |
| `-top-repos`        | `0`             | Optional cap on seed repos probed for last-year commit history, keeping the most recently active ones (`0` = unlimited) |
| `-commits-per-repo` | `500`           | Max last-year commits sampled per repo, `0` = every commit from the last year |
| `-include-forks`    | `true`          | Include forked repos in the stats                                      |
| `-include-private`  | `true`          | Include private repos in repo lists, stars, languages and commit sampling (requires `repo` PAT scope; silently no-op otherwise). Contribution totals reflect whatever the token can read |
| `-include-org-repos`| `false`         | Count org-owned repos you administer toward stars, repo count, languages, top-starred |
| `-own-owners`       | `@orgs`         | Owners whose repos are not outside on the outside-PRs card, comma-separated; `@orgs` = your orgs the token can see, empty = only `-user` |
| `-public-commit-repos` | `false`      | List only public repos on the top-repos-by-commits card, titled "Top Public Repos by Commits" |
| `-outside-prs-from-forks` | `false`   | Count only outside PRs opened from a fork in your profile |
| `-timeout`          | `30m`           | Overall fetch deadline (per generation job under `-serve`), `0` = no limit |
| `-strict`           | `false`         | Exit with an error instead of writing cards when any fetch stage fails |
| `-author-date`      | `false`         | Date commits on the punch card and most-commit-language card by author date instead of commit date |
| `-list-themes`      |                 | Print available theme ids and exit                                     |
| `-serve`            |                 | Run the [web UI](#run-the-web-ui) on this address (e.g. `:8080`) instead of generating once |
| `-data-dir`         | `data`          | Web UI only: directory holding generated cards                         |
| `-cooldown`         | `6h`            | Web UI only: minimum age of a user's cards before a sign-in or token for another account regenerates them |
| `-retention`        | `24h`           | Web UI only: delete a user's cards this long after they were generated, `0` = keep forever |
| `-workers`          | `2`             | Web UI only: concurrent generation jobs                                |
| `-oauth-client-id`  | `$GHGLANCE_OAUTH_CLIENT_ID` | Web UI only, required: GitHub OAuth App client ID for [Sign in with GitHub](#sign-in-with-github) |
| `-oauth-client-secret` | `$GHGLANCE_OAUTH_CLIENT_SECRET` | Web UI only, required: that OAuth App's client secret (never printed by `-help`) |
| `-public-url`       | `$GHGLANCE_PUBLIC_URL` | Web UI only, required: the site's external origin; the OAuth callback is `<public-url>/auth/callback` |

The web UI flags above (`-serve` through `-public-url`) are server-only:
the Action (`action.yml`, `entrypoint.sh`) does not expose them.

## Run the web UI

`-serve` turns the binary into a small web app for quickly viewing
profile cards: a form takes a GitHub username plus options, the visitor
signs in with GitHub or pastes their own token, a background job renders
every card in every theme on that token, and `/u/<username>` shows
them with a theme picker. Cards are stored on disk and survive restarts.

The web UI is for viewing, not hosting: cards are inlined into the page as
`data:` URIs, so there is no card URL to link to or put in Markdown. To
show cards in a README, use the [GitHub Action](#use-as-a-github-action-recommended)
or the [CLI](#use-as-a-cli).

The server has no GitHub token of its own. [Sign in with
GitHub](#sign-in-with-github) must be configured: `-serve` refuses to start
until the OAuth client ID, client secret and public URL are all set.

```sh
export GHGLANCE_OAUTH_CLIENT_SECRET=xxxx   # keep the secret out of the command line
ghglance -serve :8080 -data-dir data -retention 24h \
  -oauth-client-id Ov23xxxx -public-url http://localhost:8080
# open http://localhost:8080
```

| Path | Serves |
| --- | --- |
| `/` | The submission form |
| `/u/<user>` | The user's cards inlined as `data:` images (`?theme=<id>` picks the theme), or job progress while one runs |
| `/u/<user>/status` | Job status as JSON, polled by the progress page |
| `/auth/start` | Validates the form, then queues the job on a pasted token or redirects to GitHub's consent page |
| `/auth/callback` | Finishes the sign-in and queues the job |
| `/healthz` | Liveness probe |

How submissions are handled:

- **Every job runs on the visitor's token**: a sign-in token, or one they
  paste (see [Use your own token](#use-your-own-token)). The token is used
  for that one job only: never logged, never written to disk. A token for
  the username being generated keeps the ticked private and org repos and
  skips the cooldown. A token for someone else renders public data only,
  does not skip the cooldown, and is refused outright if it can read
  private repositories. The cards are visible on the site to anyone with
  the page link.
- **Failures.** A job that fails or times out at any fetch stage publishes
  nothing, so an earlier complete set stays in place.
- **Cooldown.** Cards younger than `-cooldown` are not regenerated with a
  sign-in or token for another account; the owner's own token skips the
  wait.
- **Retention.** Cards are deleted `-retention` (default `24h`) after they
  were generated, checked at startup and hourly. The user's page then
  offers a fresh generation.
- **Limits.** One queued or running job per user, at most three queued or
  running jobs per submitter at once, `-workers` jobs at once,
  `-timeout` per job, and five submissions per client followed by one
  every two minutes. A client is an IPv4 address or an IPv6 /64. Behind a
  reverse proxy on a private or loopback address, the client address comes
  from the last `X-Forwarded-For` hop.

### Sign in with GitHub

A visitor ticks their options, clicks **Sign in with GitHub & generate**,
approves once on GitHub, and lands on their cards page while the job runs.

- **Scopes follow the ticks**, never more: `read:user` for public data;
  `repo read:user` when private repos are ticked (GitHub has no read-only
  private scope); plus `read:org` when org repos are ticked too. The page
  shows the list next to the button and updates it as boxes change.
  Private repos start unticked.
- **One token per generation.** The server exchanges GitHub's code (with
  `state` bound to a short-lived cookie and PKCE `S256`) for a token, runs
  one job with it, then revokes it through GitHub's API, whether the job
  succeeded, failed or was dropped at shutdown. The token is never logged,
  stored or sent to the browser.
- **Fewer permissions granted than asked** downgrade the job to what was
  granted, and the user's page says so. Cancelling on GitHub returns to the
  form with the options kept.
- **More permissions granted than asked** stop the sign-in: GitHub folds
  every scope a user once granted the app into each new token, so a
  public-only sign-in after an earlier private one comes back with `repo`.
  The token is revoked, nothing is generated, and the form explains how to
  match the ticks or revoke the app under GitHub **Settings > Applications
  > Authorized OAuth Apps**.
- **Another account.** Signing in as `alice` to generate `bob` renders
  public data only, and is refused if private repos were ticked (the token
  would then read private repos); untick them to generate someone else.

The browser binding cookie is `__Host-ghglance_oauth` when the public URL
is https, so another site on a sibling subdomain cannot plant it. A plain
`http://` public URL cannot use that prefix, which leaves the binding
weaker; use https outside local testing.

To set it up, register an OAuth App: GitHub **Settings > Developer
settings > OAuth Apps > New OAuth App**, with

- **Homepage URL**: the site's address, e.g. `https://ghglance.example.com`
- **Authorization callback URL**: `<public-url>/auth/callback`, e.g.
  `https://ghglance.example.com/auth/callback`

Then generate a client secret and give the server all three values
(`-oauth-client-id`, `-oauth-client-secret`, `-public-url`, or the
`GHGLANCE_OAUTH_CLIENT_ID`, `GHGLANCE_OAUTH_CLIENT_SECRET` and
`GHGLANCE_PUBLIC_URL` environment variables). With any of them missing,
`-serve` exits at startup with an error naming the missing settings.

### Use your own token

Below the sign-in button, a collapsed **Or use your own token** section
takes a token the visitor creates themselves. Its **Create a token on
GitHub** button opens GitHub's new classic token page with `repo` and
`read:user` pre-ticked.

- A non-empty token takes precedence over signing in, whichever button is
  pressed, so Enter in the token field never starts a sign-in.
- It goes through the same validation, rate limit, queue, ownership,
  privacy and cooldown rules as a sign-in token.
- It is used for that one generation only and never stored, logged or
  echoed back into the form. It is not revoked: it belongs to the
  visitor, who deletes it on GitHub when done.

Each user takes about 6 MB on disk for an active profile (12 cards × every theme).

### Deploy with Docker Compose or Coolify

[`compose.yml`](./compose.yml) builds the repo's `Dockerfile`, runs
`ghglance -serve :8080 -data-dir /data`, keeps cards in the `ghglance-data`
volume, and health-checks `/healthz`. It publishes no host port: Coolify's
proxy routes the domain it generates for `SERVICE_FQDN_GHGLANCE_8080` to
port 8080 in the container.

In Coolify:

1. Create a resource from this Git repository with the **Docker Compose**
   build pack and compose file `/compose.yml`.
2. Register the [OAuth App](#sign-in-with-github) and set
   `GHGLANCE_OAUTH_CLIENT_ID`, `GHGLANCE_OAUTH_CLIENT_SECRET` and
   `GHGLANCE_PUBLIC_URL` (see [`.env.example`](./.env.example)); the public
   URL is the domain from step 3, e.g. `https://ghglance.example.com`.
   `compose.yml` requires all three and refuses to start without them.
3. Keep the generated domain or set your own on the `ghglance` service, then
   deploy.

On a plain Docker host, copy `.env.example` to `.env`, fill in the three
sign-in values, add a `ports: ["8080:8080"]` entry to the service, and run
(`.dockerignore` keeps `.env` and `data/` out of the image context):

```sh
docker compose up -d --build
```

The Action image is unchanged: `compose.yml` overrides the entrypoint, so
the Action still runs `entrypoint.sh`.

## How attribution works

**Repo sampling** uses a seed list built from `contributionsCollection.commitContributionsByRepository`, unioned across every contribution window that ends within the last year. This catches every repo you've committed in recently — not just your top-starred ones. Each year is queried a quarter at a time: the API caps that field at 100 repos per query and drops the rest without saying so, which a prolific year hits easily. A quarter that still comes back at the cap is re-asked month by month to recover the tail. Commit history is then read only back to one year ago, the window every commit-based card covers: a repo stops paging at the first page of 100 that holds no last-year commit.

**Which repos count where.** The commit-driven cards (most-commit-language, punch card, top repos by commits, and everything derived from the contribution calendar) cover repos in *any* namespace you committed to — your own, your orgs', and upstream repos you sent PRs to. The repo-driven cards (stars, repo count, languages by code size, top-starred) look only at repos you own. Set `include_org_repos` / `-include-org-repos` to also count org-owned repos where your permission is `ADMIN`; org repos you merely have read or write access to are never counted.

<a id="outside-prs"></a>**Outside PRs** counts your PRs to public repos owned by neither you nor an owner in `own_owners` (default `@orgs`: every org you belong to). It runs three GitHub searches in one request (`type:pr is:public author:<you> -user:<owner>…`), so the totals are exact, while the per-repo list reads at most the first 1,000 merged PRs. Merged counts PRs by merge date, closed unmerged (withdrawn ones included) by close date, and open is every PR still open, whatever its age. The merge rate is merged ÷ (merged + closed). Only public repos are ever counted, whatever the token can read. `@orgs` sees every membership only with a PAT that has `read:org`; with the default `github.token` it sees public memberships only, so PRs to orgs where your membership is private count as outside. List such orgs in `own_owners`, keeping in mind that the workflow file is public. With `outside_prs_from_forks`, a PR counts only when its head branch lives in a fork in your own profile, so PRs pushed from a branch of the upstream itself, or from a fork you have since deleted, are left out. The totals then come from reading each PR, not from the search counts, so each count stops at the 1,000 PRs search returns and costs one call per 100 PRs.

<a id="hidden-orgs"></a>**Hidden org memberships.** A repo owned by an org you belong to without showing it on your profile prints as "(hidden repo)" on the top-commit, top-starred and outside-PRs lists, so the cards never reveal a membership GitHub keeps private; the counts still show. ghglance compares the orgs the token can see with your public memberships (one extra REST call). That needs a PAT with `read:org`: with the default `github.token` only public memberships are visible, so nothing can be told apart and such repos print by name. If either lookup fails, the run warns and masks more, not less, until the next run.

**Commit-to-language** is byte-weighted: each commit credits every language in the repo, proportional to linguist's byte share. A commit to a 60% Go / 40% Python repo adds 0.6 to Go and 0.4 to Python, regardless of which file was touched. Caveats:

- Linguist excludes prose (Markdown, AsciiDoc, reST) from byte counts, so heavily-Markdown repos skew toward whatever small code fraction linguist did detect.
- For per-file accuracy, a future `-accurate-languages` mode is planned (per-commit REST + go-enry).

**Cost per run** (current defaults, typical user):
- ~1 profile query + 1 query for every 8 years older than a year (with `top_repos: "0"`; otherwise 4 per year) + 4 queries per recent year (+3 for any quarter that saturates) + commit history read 10 repos per query, one 100-commit page per repo per round, plus one boundary page for a repo with older history, + 4 for the org lookup, top commit repos and outside PRs. A few years of history and a few dozen active repos come to **about 15-25 GraphQL calls**; a heavy account (9 years, 100+ repos active in the last year, `commits_per_repo: "0"`) makes about 40 and takes about a minute and a half. Each run prints its real count, time and rate-limit use on one line after the fetch.
- Repos with no commits in the last year cost no commit-history call, and paging stops at the first page with no last-year commit, so `commits_per_repo: "0"` no longer walks a repo's whole history.
- One REST call (your public org list). Well under the 5000 points/hr budget.
- A 502, 503 or 504 from GitHub, or a dropped connection, is retried up to twice. A repo deleted or renamed since GitHub listed it is skipped with a count in the warnings. Any other failure leaves that stage partial with a warning, or fails the run under `strict`.

## Themes

Run `ghglance -list-themes` for the full list (65 themes ported from
github-profile-summary-cards). Built-ins include `default`, `dark`, `dracula`,
`github`, `github_dark`, `tokyonight`, `onedark`, `nord_dark`, `nord_bright`,
`gruvbox`, `radical`, `synthwave`, `monokai`, `solarized`, `solarized_dark`,
`transparent`, and more. Preview every one against real profile data in the
[demo gallery](./demo).

## Output

```
output/
  dracula/
    profile-details.svg
    stats.svg
    languages-by-size.svg
    most-commit-language.svg
    contributions-heatmap.svg
    contributions-by-year.svg
    top-commit-repos.svg
    top-starred-repos.svg
    outside-prs.svg
    streak.svg
    punch-card.svg
    records.svg
```

`output/` is entirely gitignored — it's regenerated on each run. For a
reference render of every card in every theme, see the CI-built
[`demo/`](./demo) gallery instead.

## Upgrading from v1

v2 is a breaking release; `@v1` keeps the v1 cards. To move, change
`tiennm99/ghglance@v1` to `@v2` and drop any embed of a removed card.

Removed cards (their SVGs are no longer written):

- `repos-per-language.svg`: use `languages-by-size.svg`
- `productive-time.svg`, `productive-weekday.svg`,
  `productive-time-all-time.svg`, `productive-weekday-all-time.svg`: use
  `punch-card.svg`
- `contributions.svg`, `contributions-all-time.svg`: use
  `contributions-heatmap.svg` and `contributions-by-year.svg`
- `most-commit-language-all-time.svg`: use `most-commit-language.svg`

Neither the Action nor the CLI deletes files from the output directory, so
with `commit_changes: true` the removed cards stay committed and frozen at
their v1 numbers. Delete them once, from the repo root (replace `output` with
your `out` path):

```sh
git rm --ignore-unmatch -- 'output/*/'{repos-per-language,productive-time,productive-weekday,productive-time-all-time,productive-weekday-all-time,contributions,contributions-all-time,most-commit-language-all-time}'.svg'
```

Removed rows:

- Stats: "Repos contributed to". GitHub's count leaves out only repos your
  own account owns, so your orgs' repos inflated it.
- Records: "Busiest year" (the by-year card shows it), "First contribution"
  (the profile card shows the join date) and "Most-committed repo" (the top
  repos by commits card lists it).

Commit history is now read only for the last year, which every remaining
commit-based card covers: a repo stops paging at the first page of 100
commits with none from the last year, and repos with no commit in the last
year are not read at all. Last-year numbers stay the same as v1 with two
edge cases in repos whose commit dates are out of order (merged or imported
history): with a `commits_per_repo` cap, the cap is spent only on last-year
commits, so counts can come out slightly higher; and last-year commits that
sit behind a full page of older ones are no longer reached.

## Tokens & permissions

The default `${{ github.token }}` can read public user data but will not see
your private-repo commits. For accurate stats, create a **classic** personal
access token with `read:user` and `repo`, save it as a repo secret (e.g.
`GHGLANCE_TOKEN`), and pass it via the `token` input. `include_private`
defaults to `true` so private repos are used automatically once the token
has `repo` scope; with it on, the Top starred repos card can show private repo
names.

`include_private: "false"` filters only the repo-derived data: repo lists,
stars, languages, top-starred repos and the repos sampled for the commit-based
cards. Contribution totals (commits, PRs, issues, reviews) and the
calendar-derived cards reflect whatever the token can read, because GitHub's
counters cannot be split by repo privacy. To keep private work off those too,
use a token without `repo` scope, which removes per-repo private detail, and
turn off "Private contributions" in your GitHub profile settings, which hides
the anonymised private counts.

The outside-PRs card's default `own_owners: "@orgs"` also uses `read:org`
when the token has it, to see private org memberships; see
[How attribution works](#how-attribution-works).

Enabling `include_org_repos` additionally needs `read:org` on the token, and
SSO authorization for any org that enforces it — otherwise those repos stay
invisible and the input silently changes nothing.

## Credits & inspiration

- [**github-profile-summary-cards**](https://github.com/vn7n24fzkq/github-profile-summary-cards) by [@vn7n24fzkq](https://github.com/vn7n24fzkq) — card layout, chart styles, theme palette, Octicon selection, and output structure.

## License

Apache-2.0 — see [LICENSE](LICENSE).
