# Deployment Guide

The GitHub Action is the product. The same binary can also run locally,
through `go install` or the published Docker image.

## 1. GitHub Action

### Workflow template

File: `.github/workflows/ghglance.yml` in your profile repo.

```yaml
name: ghglance

on:
  schedule:
    - cron: "0 0 * * *"        # daily at 00:00 UTC
  workflow_dispatch:

permissions:
  contents: write              # the Action commits the cards

jobs:
  cards:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v5
      - uses: tiennm99/ghglance@v4
        with:
          token: ${{ secrets.GHGLANCE_TOKEN || github.token }}
          themes: alucard,dracula
          tz: Asia/Ho_Chi_Minh
          # start_of_week: monday   # optional; default sunday
```

The inputs and their defaults are declared in `action.yml`: `user` defaults
to the repository owner, `out` to `output`, and `commit_changes` is on, so
the cards are committed to the checked-out branch as `github-actions[bot]`
with the message `chore: update ghglance cards`, together with anything else
in that folder. With `out: .` only the cards are committed. Set `commit_changes: "false"`
to handle the files yourself in a later step.

### Token

`GHGLANCE_TOKEN`: a **classic** personal access token (the README's quick start has the short version) with:

| Scope | Needed for |
| --- | --- |
| `read:user` | Basic profile fields, contribution calendar |
| `repo` | Private repos and contributions; without it the cards show public data only |
| `read:org` | Seeing private org memberships, so repos of those orgs are masked and their PRs are not counted as outside PRs |

The default `${{ github.token }}` sees public data only. Create the token at
<https://github.com/settings/tokens> → "Generate new token (classic)", then
save it as the repo secret `GHGLANCE_TOKEN`.

Private repo names never appear on a card: the top-repos lists show public
repos only, and repos of orgs whose membership the user keeps private (as far
as the token can see) are left out or masked. Private activity still counts toward totals, calendars and language
shares.

### Embedding in README

```md
![Profile: account age, repos, followers and links](./output/dracula/profile-details.svg)
![All-time contributions, commits, PRs, issues, reviews and stars](./output/dracula/stats.svg)
![Languages by code size](./output/dracula/languages-by-size.svg)
![Languages by commits in the last year](./output/dracula/most-commit-language.svg)
![Contribution calendar of the last year](./output/dracula/contributions-heatmap.svg)
![Contributions by year and month](./output/dracula/contributions-by-year.svg)
![Top repos by commits](./output/dracula/top-commit-repos.svg)
![Most-starred repos](./output/dracula/top-starred-repos.svg)
![Pull requests to other people's repos](./output/dracula/outside-prs.svg)
![Current and longest contribution streak](./output/dracula/streak.svg)
![Commits by weekday and hour](./output/dracula/punch-card.svg)
![Best day, week and month](./output/dracula/records.svg)
![Repos worked on in the last 12 weeks](./output/dracula/recent-focus.svg)
![Most-starred projects that merged my pull requests](./output/dracula/notable-contributions.svg)
```

These are all 14 cards, in the order of `allCards` in `internal/card/card.go`.

## 2. Local runs

```sh
go install github.com/tiennm99/ghglance/v4@latest
ghglance -user YOUR_USERNAME -token "$GITHUB_TOKEN" -themes dracula
```

Requires Go 1.26+. Puts the binary in `$(go env GOPATH)/bin`. The flags are
declared in `main.go`; `ghglance -h` lists them.

The image's entrypoint is the Action's `entrypoint.sh`, so run the binary
directly:

```sh
docker run --rm -v "$PWD/output:/output" --entrypoint ghglance \
  ghcr.io/tiennm99/ghglance -user YOUR_USERNAME -token "$GITHUB_TOKEN" -out /output
```

## Docker image

Published to `ghcr.io/tiennm99/ghglance:<tag>` on each plain `vX.Y.Z` release (prerelease tags publish nothing) via `.github/workflows/release.yml` (buildx, multi-tag: exact version, major.minor, major, latest). A floating tag moves only when the release is the highest version it covers, so a patch to an older major leaves `latest` alone.

The Action runs the image its own release published: `action.yml` names it
by exact version (`image: docker://ghcr.io/tiennm99/ghglance:X.Y.Z`), so a
run pulls a finished image instead of building the Dockerfile, and a caller
pinned to `@vX.Y.Z` runs exactly that release. Image tags drop the `v`
(`4.0.0`, `4.0`, `4`, `latest`).

## Release process

1. Set `image:` in `action.yml` to `docker://ghcr.io/tiennm99/ghglance:4.1.0`
   (the version about to be tagged) and commit it.
2. Tag: `git tag -a v4.1.0 -m "..." && git push origin v4.1.0`.
   `release.yml` runs `go vet` + `go test`, and checks that `action.yml`
   names this version's image, as a gate before the other jobs. If either
   fails, nothing ships.
3. On green, the `docker` job builds the image, runs
   `scripts/test-entrypoint.sh` in it and pushes it to GHCR, then the
   `github-release` job creates the GitHub release. Its generated notes list
   merged PRs only, so they are empty for work pushed straight to `main`;
   write them by hand with `gh release edit vX.Y.Z --notes-file <file>`.
4. The `update-major-tag` job force-moves the floating major tag (e.g. `v4`)
   to this release's commit after test, docker and github-release pass. It is
   skipped when a higher version of that major exists, as on a re-run of an
   old release. Never re-run a release up to v4.0.1: a re-run uses the
   workflow of its own commit, which lacks this check.
   Consumers pinned to `tiennm99/ghglance@v4` pick up the release on their
   next Action run without a workflow edit. The tag is named after the
   pushed tag's major, so the first release of a new major creates its tag
   and leaves the previous major's tag on its last release.
5. Docker base images and third-party actions are SHA-pinned (with version
   comments) so mutable-tag changes upstream can't rewrite a released image.
   The digests also hold back security fixes, so before a release refresh both
   in the `Dockerfile` from
   `docker buildx imagetools inspect golang:1.26-alpine` (and `alpine:3.25`),
   and move to a newer line before the current one reaches end of life.
6. **Marketplace:** the listing name comes from `name:` in `action.yml`.
   GitHub has no API for publishing, so each release needs a tick in the web
   UI: follow the link in the release run's summary and tick "Publish this
   Action to the GitHub Marketplace". The run warns when
   <https://github.com/marketplace/actions/ghglance> does not open.

## Rollback

By the time a release is found broken, `update-major-tag` has already
force-moved `v4` to it, and deleting the patch tag does not move `v4` back.
Every caller on `@v4` keeps running the broken release until `v4` is
re-pointed.

1. Re-point the floating tag at the last good release:
   `git tag -f v4 v4.0.0 && git push -f origin v4`. This fully restores
   Action callers, because the `action.yml` at that commit names that
   release's exact image.
2. Delete the bad tag and its release: `git push --delete origin v4.1.0`,
   then delete the GitHub release.
3. Fix GHCR. The bad release also moved `4`, `4.<minor>` and `latest`.
   Re-point each to the last good image, for example
   `docker buildx imagetools create -t ghcr.io/tiennm99/ghglance:4 ghcr.io/tiennm99/ghglance:4.0.0`
   (repeat for `4.<minor>` and `latest`), then delete the bad `4.1.0` image
   version. If the bad release was the first in its minor line, delete its
   `4.<minor>` tag instead of re-pointing it.

## Rate limit considerations

| Scenario | GraphQL calls per run | Notes |
| --- | --- | --- |
| Small account (`octocat`, measured) | 15 | Well under 5000 pts/hr |
| Active user (17 years, about 30 seed repos; `yyx990803`, measured) | 34 | Still comfortable |
| Adversarial user with 500+ committed repos/year | Capped by `maxRepositories: 100` per quarter query, re-asked by month when saturated | Long tail past the month ceiling drops with a warning |

One REST call per run (the public org list behind the hidden-membership mask), counted against the separate 5000/hr core limit.

The client auto-handles rate-limit responses: a 429, a primary-limit 403 (`X-RateLimit-Remaining: 0`), a secondary-limit 403 (`Retry-After` or a "secondary rate limit" body), or a GraphQL `RATE_LIMITED` error inside a 200. It waits once and retries: for `Retry-After` when sent, else until `X-RateLimit-Reset` when the primary quota is spent, else 60 s. A wait longer than 5 min fails at once so CI can reschedule instead of burning runner time. The whole fetch is capped at 30 minutes; `SIGINT`/`SIGTERM` cancels in-flight requests cleanly.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| "error: fetch profile: graphql: Could not resolve to a User" | Username typo |
| "error: unknown timezone" | `tz` is not an IANA name, e.g. `Asia/Ho_Chi_Minh` |
| "no GitHub token" | The secret named in the workflow is missing or misspelled, or `GITHUB_TOKEN` is unset locally |
| "http 401" | Token expired or lacks `read:user` |
| "rate limit resets in 42m (>5m0s max wait)" | Client refused to sleep through a long window; reschedule the Action |
| "no git checkout in the workspace" | `actions/checkout` is missing before the step, or it uses `path:` |
| "the checkout is not on a branch" | The workflow ran on a tag or pull request; set `ref:` on `actions/checkout` |
| "http 403" on non-rate-limit path | PAT scope too narrow |
| Run fails with a fetch-stage error | No cards were written and the previous ones stay; rerun the workflow |
| Blank contribution chart | User has 0 contributions in their window; expected |
| Private activity missing | The token is the default `GITHUB_TOKEN` or lacks `repo` |
| Nothing committed by the Action | Check `permissions: contents: write` in the workflow, and that `commit_changes` is `true` |
