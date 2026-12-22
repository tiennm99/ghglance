# ghglance

> Fourteen SVG cards for your GitHub profile README in the Dracula colours, light and dark, refreshed by a GitHub Action.

[![Marketplace](https://img.shields.io/badge/Marketplace-ghglance-2f81f7?logo=github)](https://github.com/marketplace/actions/ghglance)
[![Release](https://img.shields.io/github/v/release/tiennm99/ghglance?color=blue)](https://github.com/tiennm99/ghglance/releases/latest)
[![License](https://img.shields.io/github/license/tiennm99/ghglance?color=green)](./LICENSE)

## Quick start

1. Optional, to count private work: create a
   [**classic** personal access token](https://github.com/settings/tokens/new?description=ghglance&scopes=read:user,repo,read:org)
   with `read:user` and `repo` (`read:org` keeps private org memberships
   private), and save it as the secret `GHGLANCE_TOKEN` in your profile repo
   (the one named after your username).
2. Add `.github/workflows/ghglance.yml` to your profile repo:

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
         - uses: tiennm99/ghglance@v4
           with:
             token: ${{ secrets.GHGLANCE_TOKEN || github.token }}
             themes: alucard,dracula
             tz: Asia/Ho_Chi_Minh
   ```

3. Run it once from the Actions tab, then embed the cards, two per line. A
   `<picture>` follows the viewer's light or dark mode:

   ```html
   <p align="center">
   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="./output/dracula/stats.svg">
     <img src="./output/alucard/stats.svg" alt="All-time contributions, commits, PRs, issues, reviews and stars">
   </picture>
   <picture>
     <source media="(prefers-color-scheme: dark)" srcset="./output/dracula/streak.svg">
     <img src="./output/alucard/streak.svg" alt="Current and longest contribution streak">
   </picture>
   </p>
   ```

Without the secret the Action uses the built-in `GITHUB_TOKEN`, which sees
public data only and cannot tell which org memberships you keep private.

## Preview — dracula theme

Rendered for the author by
[`.github/workflows/demo.yml`](./.github/workflows/demo.yml) on every push to
`main`. The light `alucard` cards are in the [demo gallery](./demo).

<p align="center">
<img src="./demo/dracula/profile-details.svg" alt="Profile: account age, repos, followers and links" />
<img src="./demo/dracula/stats.svg" alt="All-time contributions, commits, PRs, issues, reviews and stars" />
</p>

<p align="center">
<img src="./demo/dracula/languages-by-size.svg" alt="Languages by code size" />
<img src="./demo/dracula/most-commit-language.svg" alt="Languages by commits in the last year" />
</p>

<p align="center">
<img src="./demo/dracula/contributions-heatmap.svg" alt="Contribution calendar of the last year" />
<img src="./demo/dracula/contributions-by-year.svg" alt="Contributions by year and month" />
</p>

<p align="center">
<img src="./demo/dracula/top-commit-repos.svg" alt="Top repos by commits" />
<img src="./demo/dracula/top-starred-repos.svg" alt="Most-starred repos" />
</p>

<p align="center">
<img src="./demo/dracula/outside-prs.svg" alt="Pull requests to other people's repos" />
<img src="./demo/dracula/streak.svg" alt="Current and longest contribution streak" />
</p>

<p align="center">
<img src="./demo/dracula/punch-card.svg" alt="Commits by weekday and hour" />
<img src="./demo/dracula/records.svg" alt="Best day, week and month" />
</p>

<p align="center">
<img src="./demo/dracula/recent-focus.svg" alt="Repos worked on in the last 12 weeks" />
<img src="./demo/dracula/notable-contributions.svg" alt="Most-starred projects that merged my pull requests" />
</p>

## Cards

Each run writes all fourteen to `<out>/<theme>/`:

| File | Shows |
| --- | --- |
| `profile-details.svg` | Name, account age, repos, followers, company, location, website, join date |
| `stats.svg` | All-time contributions, commits, PRs, issues and PR reviews, each with its last-year figure, and stars |
| `languages-by-size.svg` | Code size per language across your own non-fork repos, and the total |
| `most-commit-language.svg` | Last year's commits per language, and how many commits that covers |
| `contributions-heatmap.svg` | The last year's contribution calendar and its total |
| `contributions-by-year.svg` | A year by month grid with each year's total, the peak year highlighted |
| `top-commit-repos.svg` | The 7 public repos you committed to most last year |
| `top-starred-repos.svg` | Your 7 most-starred public repos |
| `outside-prs.svg` | Last year's PRs to other people's public repos: merged, merge rate with the counts behind it, repos, top repos |
| `streak.svg` | Current and longest streak, active days, and the share of days active in each month |
| `punch-card.svg` | Commits by weekday and hour in your timezone, and the busiest hour |
| `records.svg` | Best day, week and month ever, each beside its neighbours and a typical one |
| `recent-focus.svg` | The 7 public repos you committed to most in the last 12 weeks, week by week |
| `notable-contributions.svg` | The 7 most-starred public projects that merged your PRs last year |

How each number is counted: [docs/attribution.md](./docs/attribution.md).

## Inputs

| Input | Default | Description |
| --- | --- | --- |
| `user` | repo owner | GitHub username to summarize |
| `token` | `${{ github.token }}` | Classic PAT with `read:user` + `repo` (and `read:org`) for private data |
| `themes` | `dracula` | `dracula`, `alucard` (its light variant), or both separated by a comma |
| `tz` | `UTC` | IANA timezone for the punch card |
| `start_of_week` | `sunday` | First day of the week for the heatmap, punch card and best week |
| `out` | `output` | Output directory |
| `commit_changes` | `true` | Commit the cards back to the checked-out branch |

A failed fetch fails the step and commits nothing, so the last complete
cards stay.

## Upgrading from v3

Change `tiennm99/ghglance@v3` to `@v4`.

- **Themes removed:** all but `dracula`. Set `themes` to `dracula`, to the new
  light `alucard`, or to both, and update the folder names in your README. To
  keep another theme, stay on `@v3`. To ask for one back, open a
  [feature request](https://github.com/tiennm99/ghglance/issues/new).
- **New colours:** charts and headline numbers share one main colour, words
  stay quiet, and one stand-out colour marks the peak of each chart. `dracula`
  now follows the official specification.

## Upgrading from v2

Change `tiennm99/ghglance@v2` to `@v4`, follow the section above, and then this
one. Card filenames are unchanged.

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
- **Gone:** the web UI and the prebuilt CLI binaries. To run
  locally with Go or Docker, see
  [Local runs](./docs/deployment-guide.md#2-local-runs).

## Credits

Colours are from the [Dracula](https://draculatheme.com/spec) specification.
Card layout, chart styles and Octicons follow
[github-profile-summary-cards](https://github.com/vn7n24fzkq/github-profile-summary-cards)
by [@vn7n24fzkq](https://github.com/vn7n24fzkq).

## License

Apache-2.0, see [LICENSE](LICENSE).
