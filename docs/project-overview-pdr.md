# ghglance — Product Development Requirements

## One-liner

A GitHub Action, backed by a single-binary Go CLI, that renders 12 themed SVG cards summarising a GitHub user's profile, public and (with a token that can read them) private activity, for embedding in a profile README.

## Users

- **Primary**: GitHub users maintaining a profile README who want auto-updating stat cards without running a server: the Action needs nothing hosted and few settings.
- **Secondary**: Tools integrating profile summaries (dashboards, portfolio sites).

## Non-goals

- WakaTime-style editor telemetry.
- Cloning repos or running linguist locally (lowlighter/metrics territory). A future `-accurate-languages` mode may add per-commit REST classification; clone mode stays out of scope.
- Hosting cards at stable URLs, a web UI, or an embeddable image API. Cards are files the Action commits.
- Tuning knobs for every fetch setting. The Action exposes the inputs in `action.yml`; everything else is one fixed value in `main.go`.

## Value proposition vs alternatives

| Tool | Language | Runs as | Solves per-commit attribution? |
| --- | --- | --- | --- |
| anuraghazra/github-readme-stats | JS | hosted service | No (byte-size only) |
| vn7n24fzkq/github-profile-summary-cards | TS | Action + hosted | No (primary-language-per-repo) |
| lowlighter/metrics (indepth) | JS | Action | Yes (clones + linguist-js) |
| **ghglance** | Go | Action + CLI | Partial (byte-weighted today; REST-per-commit planned) |

Distinguishing traits:
- **Single binary**: no Node, no Ruby, no Docker needed for CLI usage.
- **Seed-list sampling**: commit-history probes land on repos the user actually committed in (via `contributionsCollection.commitContributionsByRepository`), not top-starred or owned-only.
- **Last-year commit window**: commit history is read only back to one year ago, so the commit-based cards cost one page per 100 recent commits, not per 100 lifetime commits.
- **Accurate, safe defaults**: forks and private repos count, so cards reflect real activity, while private repo names never print; a token without `repo` scope simply yields public data.

## Functional requirements

| # | Requirement |
| --- | --- |
| F1 | Render every card registered in `allCards` (`internal/card/card.go`) per selected theme (see `docs/system-architecture.md`) |
| F2 | Support 65 themes ported from github-profile-summary-cards |
| F3 | Handle the full username→profile→cards flow in a single invocation |
| F4 | Package as a GitHub Action that commits its output by default (`commit_changes`) |
| F5 | Fail without writing cards when any fetch stage fails, so a partial fetch never replaces complete cards |
| F6 | Apply byte-weighted commit-to-language attribution |
| F7 | Render the contribution calendar as a last-year heatmap, lifetime by-year bars, streaks and personal-best records |
| F8 | Support IANA timezones for the punch card (display `UTC±H[:MM]`) |

## Non-functional requirements

| Axis | Target |
| --- | --- |
| Runtime (scheduled Action) | < 60 s for typical user |
| GraphQL calls per run | < 100 |
| REST calls per run | 1 (public org memberships; may grow with future modes) |
| Dependencies | stdlib only (no Go module deps required) |
| Binary size | < 15 MB stripped |
| SVG output correctness | XML-escaped, no script injection from user data |

## Success metrics

- Cards render identically across `dracula`, `github`, `github_dark`, `nord_bright`, `tokyonight`.
- Test suite covers rendering, XML escaping, number formatting, language sort.
- `go vet ./...` and `go test ./...` clean on every commit.

## Open questions

Planned follow-on work lives in [`project-roadmap.md`](./project-roadmap.md).
