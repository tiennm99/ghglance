# Roadmap

What's planned next and what's intentionally out of scope. Completed work lives in the git log and GitHub Releases; this file doesn't rehash it.

## Planned

No date is set for v5; the two number-changing fixes waiting for it are in [BACKLOG.md](../BACKLOG.md#for-v5). The Action keeps a small, fixed set of inputs, so ideas that need a new tuning flag (per-commit language classification, clone-based lifetime language stats, repo exclusion lists, wider repo affiliations) are out of scope below.

More themes come back only on request, also in the backlog.

## Out of scope (by design)

| Limitation | Reason |
| --- | --- |
| Markdown/prose excluded from byte counts | Linguist's default — we defer to it |
| No hosted service, web UI, or card-by-URL / embeddable image API | Cards are committed by the Action or written by the CLI |
| No WakaTime integration | Other tools already cover this (`athul/waka-readme`, `anmol098/waka-readme-stats`) |
| Hard 340 px card width | Matches github-profile-summary-cards; customising would cascade through every chart's geometry |
| No per-commit or clone-based language classification | Costs a REST call per commit or a clone per repo, and would need its own flag |
| No grades, ranks, trophies or percentiles | A score needs a population GitHub does not publish, and a letter hides the numbers a visitor can check |
| No repo exclusion list or extra repo affiliations | Each would be a new tuning input; the Action keeps its settings fixed |
