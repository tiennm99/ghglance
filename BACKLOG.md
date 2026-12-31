# Backlog

Candidates that nobody is working on. Any of them may be dropped.

- **More themes.** v4 keeps only `dracula` and `alucard`. Another theme comes
  back only when someone opens a feature request for it, and only after its
  palette is reviewed: every colour fits its role in
  [docs/design-guidelines.md](docs/design-guidelines.md) (one main colour, quiet
  text, one stand-out highlight), `TestPalettesAreReadable` passes, and all 14
  cards look right when rendered. The 65 earlier palettes are in
  [`internal/theme/theme.go` at v3.2.0](https://github.com/tiennm99/ghglance/blob/v3.2.0/internal/theme/theme.go).

## For v5

These move numbers on cards people already show, so they wait for the next major.

- **Current streak west of UTC.** The contribution calendar gains a new, empty
  day at 00:00 UTC, while it is still the day before in the Americas. The
  one-day grace in `computeStreak` is spent on that empty day, so a run at that
  hour, the README's example schedule, shows a current streak of 0 to someone
  who commits in the evening. Fix: keep today's date in `tz` on `Profile`, and
  skip empty days after it before the existing grace. Total, active days and
  the longest streak stay as they are. `tz` then also decides the streak's
  "today", so update its description in `main.go`, `action.yml`, `README.md`
  and `docs/system-architecture.md`. Until then, a cron hour late in the local
  day avoids it.
- **Accounts with more than 1,000 repos.** `FetchProfile` stops after 10 pages,
  so the repo count, stars and languages by size leave out the repos with the
  fewest stars; the run only warns. Fix: page until `hasNextPage` is false, then
  drop the warning and the 1,000-repo limit in `docs/attribution.md` and
  `docs/system-architecture.md`.
