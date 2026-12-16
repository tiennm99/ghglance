# ghglance

> Twelve themed SVG cards for your GitHub profile README, refreshed by a GitHub Action.

[![Marketplace](https://img.shields.io/badge/Marketplace-ghglance-2f81f7?logo=github)](https://github.com/marketplace/actions/ghglance)
[![Release](https://img.shields.io/github/v/release/tiennm99/ghglance?color=blue)](https://github.com/tiennm99/ghglance/releases/latest)
[![License](https://img.shields.io/github/license/tiennm99/ghglance?color=green)](./LICENSE)

## Quick start

1. Create a **classic** personal access token with `read:user` and `repo`
   (add `read:org` to keep private org memberships private), and save it as
   the secret `GHGLANCE_TOKEN` in your profile repo (the one named after your
   username).
2. Add `.github/workflows/ghglance.yml`:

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
         - uses: tiennm99/ghglance@v3
           with:
             token: ${{ secrets.GHGLANCE_TOKEN }}
             themes: github,github_dark
             tz: Asia/Ho_Chi_Minh
   ```

3. Run it once from the Actions tab, then embed the cards, two per line. A
   `<picture>` follows the viewer's light or dark mode:

   ```html
   <p align="center">
   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="./output/github_dark/stats.svg">
     <img src="./output/github/stats.svg" alt="stats">
   </picture>
   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="./output/github_dark/streak.svg">
     <img src="./output/github/streak.svg" alt="streak">
   </picture>
   </p>
   ```

Without a token the Action still runs on the built-in `GITHUB_TOKEN`, which
sees public data only.

## Preview — dracula theme

Rendered for the author by
[`.github/workflows/demo.yml`](./.github/workflows/demo.yml) on every push to
`main`. All 65 themes
are in the [demo gallery](./demo).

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

## Cards

Each run writes all twelve to `<out>/<theme>/`:

| File | Shows |
| --- | --- |
| `profile-details.svg` | Name, company, location, website, join date, followers, repos |
| `stats.svg` | Commits (all time and last year), PRs, PR reviews, issues, stars |
| `languages-by-size.svg` | Code size per language across your own repos |
| `most-commit-language.svg` | Last year's commits per language |
| `contributions-heatmap.svg` | The last year's contribution calendar and its total |
| `contributions-by-year.svg` | Contributions per year, the peak year highlighted |
| `top-commit-repos.svg` | The 7 public repos you committed to most last year |
| `top-starred-repos.svg` | Your 7 most-starred public repos |
| `outside-prs.svg` | Last year's PRs to other people's public repos: merged, merge rate, repos, top repos |
| `streak.svg` | Current and longest streak, active days |
| `punch-card.svg` | Commits by weekday and hour in your timezone |
| `records.svg` | Best day, week and month ever |

How each number is counted: [docs/attribution.md](./docs/attribution.md).

## Inputs

| Input | Default | Description |
| --- | --- | --- |
| `user` | repo owner | GitHub username to summarize |
| `token` | `${{ github.token }}` | Classic PAT with `read:user` + `repo` (and `read:org`) for private data |
| `themes` | `dracula` | Comma-separated theme ids, or `all` |
| `tz` | `UTC` | IANA timezone for the punch card |
| `start_of_week` | `sunday` | First day of the week for the heatmap, punch card and best week |
| `out` | `output` | Output directory |
| `commit_changes` | `true` | Commit the cards back to the checked-out branch |

A failed fetch fails the step and commits nothing, so the last complete
cards stay. Themes: run `docker run --rm --entrypoint ghglance ghcr.io/tiennm99/ghglance -list-themes`
or browse the [demo gallery](./demo).

## Upgrading from v2

Change `tiennm99/ghglance@v2` to `@v3`. Card filenames are unchanged.

- **Inputs removed:** `top_repos`, `commits_per_repo`, `timeout`, `strict`,
  `author_date`, `include_forks`, `include_private`, `include_org_repos`,
  `own_owners`, `public_commit_repos`, `outside_prs_from_forks`,
  `commit_message`, `commit_branch`, `author_name`, `author_email`. Delete
  them from your workflow. Each now has one fixed behavior: a failed fetch
  fails the run, commits are dated by author date, top lists show public
  repos only, and org repos do not count toward stars, repos and languages.
- **Defaults changed:** `user` defaults to the repo owner and
  `commit_changes` to `true`.
- **New look:** one type scale across every card. Titles carry their
  period as a note on the right, Records and Outside PRs use headline
  numbers like Streak, and private repo names never appear.
- **Gone:** the web UI and the prebuilt CLI binaries. To run locally, use
  `go run github.com/tiennm99/ghglance/v3@latest -user <login>`, or the
  image: `docker run --rm --entrypoint ghglance ghcr.io/tiennm99/ghglance -user <login>`.

## Credits

Card layout, chart styles, themes and Octicons follow
[github-profile-summary-cards](https://github.com/vn7n24fzkq/github-profile-summary-cards)
by [@vn7n24fzkq](https://github.com/vn7n24fzkq).

## License

Apache-2.0, see [LICENSE](LICENSE).
