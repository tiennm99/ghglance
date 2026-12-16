# Design Guidelines

Visual conventions for ghglance SVG cards. All cards share one frame and one
type scale so they stack cleanly in a README — two cards sit side by side
inside GitHub's ~816 px content column. The constants live in
`internal/card/svg.go`; this file explains the rules they encode.

## Card frame

| Property | Value |
| --- | --- |
| Width × Height | **340 × 200** (`cardW`, `cardH`) for every card |
| Margins | 20 px left and right (`cardInset`) |
| Corner radius | 6 px |
| Stroke | `theme.Stroke` at `theme.StrokeOpacity` |
| Fill | `theme.Background` |
| Font family | `'Segoe UI', Ubuntu, Sans-Serif` |

`header(t, title, note)` draws the frame, the title at (20, 30) and an
optional note right-aligned at x=320 on the same baseline.

## Type scale

Exactly four font sizes. Every `<text>` uses one of them, and
`TestOnlyFourFontSizes` fails on any other:

| Constant | Size | Used for |
| --- | --- | --- |
| `fontTitle` | 15 | The card title, weight 600, `theme.Title` |
| `fontBody` | 12 | Content: row labels and values, legends, list names and values, labels under a headline number, empty-state placeholders |
| `fontNote` | 10 | The title note, axis ticks, dates, captions, detail lines |
| `fontHero` | 28 | Headline numbers, weight 700, `theme.Accent` |

The title is never shrunk: when it would run into the note it is truncated
to fit (`TestHeaderTruncatesBesideNote`). The note carries the period, the
timezone or a total, so titles carry no parentheses.

## Titles and notes

| Card | Title | Note |
| --- | --- | --- |
| profile-details | Display name (login when there is none) | `@login` when there is a name |
| stats | Stats | — |
| languages-by-size | Languages by Size | — |
| most-commit-language | Languages by Commits | `last year` |
| contributions-heatmap | Contributions | `<total> · last year` |
| contributions-by-year | Contributions by Year | `since <first year>` |
| top-commit-repos | Top Repos by Commits | `public · last year` |
| top-starred-repos | Top Starred Repos | — |
| outside-prs | Outside PRs | `last year` |
| streak | Streak | `all time` |
| punch-card | Punch Card | `last year · UTC±X` |
| records | Records | `all time` |

## Card order

One order serves `allCards` in `internal/card/card.go`, the README tables and snippets, the demo gallery (`row_pair` in `.github/workflows/demo.yml`) and the author's profile README. Two per row, each row a centred `<p align="center">` line rather than a bordered table:

| Row | Left | Right |
| --- | --- | --- |
| 1 | profile-details | stats |
| 2 | languages-by-size | most-commit-language |
| 3 | contributions-heatmap | contributions-by-year |
| 4 | top-commit-repos | top-starred-repos |
| 5 | outside-prs | streak |
| 6 | punch-card | records |

Pair cards of the same form where one exists.

## Theme role mapping

| Theme field | Used for |
| --- | --- |
| `Title` | Card title text |
| `Text` | Content (labels, names) and every small data line: title notes, captions, dates, detail lines, by-year bar values |
| `Background` | Card fill + stroke around donut slices to separate colors |
| `Stroke` + `StrokeOpacity` | Card outline |
| `Muted` | Axis lines and axis ticks, icons, empty punch-card slots, the "Other" donut slice, empty-state placeholders. Never data: on several light themes it is too faint at 10 px |
| `Accent` | Bars, dots, values, headline numbers, fallback slice color |

Cards MUST NOT hardcode colors outside these fields. If a new visual needs a shade, pick the closest existing field or a `mixHex` blend of two — don't extend the schema without a strong reason.

## Shared layouts

Most cards are built from four helpers, so the same element sits in the same
place on every card.

### Icon rows (`writeIconRows`: profile, stats)

One Octicon (scaled to 12 px, `theme.Muted`) at x=20, a `fontBody` label in
`theme.Text` at x=40, and an optional `fontBody` weight-600 value in
`theme.Accent` right-aligned at x=320. Rows are 20 px apart and centred
vertically: six rows start at y=68, and fewer rows move down half a row
each. Labels truncate at 40 runes.

Stats always has six rows: commits (all time), commits (last year), PRs, PR
reviews (last year), issues, stars. The profile lists the filled-in fields
(company, location, website), then the join date
(`Joined May 7, 2018 (8 years ago)`), followers and repo count.

### Headline numbers (`writeHeroes`: streak, records, outside PRs)

Equal columns across the card (three columns of 113 px). Each column has the
`fontHero` number centred at y, a `fontBody` label in `theme.Text` 22 px
below, and an optional `fontNote` detail in `theme.Text` 40 px below. Streak
and records put the number at y=100 (`heroY`); outside PRs at y=70, leaving
room for its list. Streak and records format numbers with `heroInt`, in
full below 100,000 and compact from there (`123k`); outside PRs uses
`compactInt`, compact from 1,000. Either way a number never outgrows its
column.

- **Streak:** Current streak, Longest streak, Active days. Details are the
  streak's date range (`Jan 2–Dec 31` in the series' last year,
  `Mar 30–Sep 21 2025` in an earlier year, `2024–2026` across years) and
  `of N (P%)` for active days, where N counts from the first active day.
- **Records:** Best day (`Nov 17, 2026`), Best week (`from Nov 16, 2026`),
  Best month (`Nov 2026`). With no data each number is a dash.
- **Outside PRs:** Merged, Merge rate (merged ÷ decided, a dash when nothing
  is decided), Repos; then the top 3 repos by merged PRs as dotless bar rows
  from y=128. Repos of hidden orgs print `(hidden repo)`.

### Bar rows (`writeBarRows`: top commit repos, top starred repos, outside PRs)

| Metric | Value |
| --- | --- |
| Row spacing | 20 px; first baseline y=55 on the top lists (up to 7 rows) |
| Dot | r=4 at x=24, language colour; outside PRs draws none, since its dots would all share the accent |
| Name | `fontBody`, `theme.Text`, from x=34 truncated at 24 runes with a dot, from x=20 at 26 runes without, so it ends before the bar either way |
| Bar | `x ∈ [210, 262]`, 10 px tall, `theme.Accent` over a 15 % ghost track, scaled to the list's largest value |
| Value | `fontBody` weight 600, `theme.Accent`, right-aligned at x=320; star counts compact from 1,000 (`1.2k ★`) |

Both top lists show public repos only, so every name is one a visitor can
open; repos of orgs whose membership the user keeps private are left out.

### Empty state (`writeEmpty`)

A card with no data prints one `fontBody` placeholder in `theme.Muted`,
centred in the body (x=170, y=119).

## Card-specific layouts

### Donut cards (languages by size, languages by commits)

| Metric | Value |
| --- | --- |
| Donut centre | `(255, 111)`, level with the legend's middle |
| Radii | outer 55, inner 32 |
| Entries | 7 rows max, "Other" inclusive (6 named + "Other" when there is a tail) |
| Slice stroke | `theme.Background`, 1.5 px |
| Legend | From (20, 55), 20 px rows: an 8 px circle in the language colour (like the repo dots), the name in `theme.Text` from x=34 truncated at 14 runes, and the bold `theme.Accent` percentage right-aligned at x=175 |

Language colors come from linguist via GraphQL. Missing colors fall back to `theme.Accent`; the folded "Other" slice uses `theme.Muted`, since the accent can match a real language's colour. Percentages are whole numbers; a nonzero share below 1 % prints `<1%`.

With **exactly one slice**, the renderer emits two concentric `<circle>` elements instead of a pie arc, because SVG's `A` command from point P back to the same P draws nothing (`TestDonutSingleSlice`).

### Heatmap (contributions-heatmap)

| Metric | Value |
| --- | --- |
| Layout | **Two stacked halves** of ~27 weeks each at 8 × 8 cells with a 1 px gap. A single row of 53 weeks would force 4 × 4 cells |
| Position | Centred: `leftPad 60` for the weekday labels plus 27 weeks; top half at y=52, the second half 13 px below it |
| Cell colour | 5-step ramp `mixHex(Background, Accent, r)` for `r` = 0.12, 0.25, 0.5, 0.75, 1. Empty days get the faint first step, never the bare background; active days are split at the quartiles of the active days' counts, as GitHub does, and the busiest day always gets the full accent |
| Weekday labels | Rows 1, 3, 5, right-aligned in the left gutter; row 0 = `-start-of-week` (default Sunday) |
| Month labels | Above the first week holding a 1st-of-month; skipped past x=320 |
| Hover | `<title>YYYY-MM-DD — N</title>` per cell |

The year total is in the title note, not beside the grid.

### Bar chart (contributions-by-year)

| Metric | Value |
| --- | --- |
| Chart area | No Y axis; spans `x ∈ [20, 320]`, baseline at y=154 |
| Bars | One per year from the first active year, zero years included |
| Bar fill | `theme.Accent` for the peak year; `mixHex(Background, Accent, 0.55)` for the rest |
| Values | Each bar prints its `compactInt` value above it, and is left off when wider than the bar |
| Minimum bar | 2 px for any year with a contribution |
| Year labels | Every few years so labels never overlap; the last year always shows |
| Hover | `<title>YYYY — N contributions</title>` |

### Punch card

Weekday × hour dots from (42, 48), 12 px across and 17 px down; dot area
scales with the slot's commit count, and empty slots get a 1 px `theme.Muted`
dot. Hour ticks every 3 h. One centred `fontNote` caption at y=190 names the
busiest slot (`Busiest: Mon 16:00 · 151 commits`, ties to the first slot in
display order).

## Icons

- Sourced from [Primer Octicons](https://primer.style/octicons/) 16×16 set.
- Stored as raw `<path d="…"/>` strings in `internal/card/icons.go`.
- Rendered by `writeIconRows` inside `<g transform="translate(x,y) scale(0.75)">`, scaled to the 12 px row.

Add new icons by copying the `<path>` from Octicons and appending to `icons.go`. Keep them to the same 16×16 viewBox so the existing scale math applies.

## Fit-the-frame invariant (MUST hold before release)

Every card MUST render entirely inside the 340 × 200 frame **for every profile the card can encounter**, not just the author's. `TestCardsFitFrame` renders every card against an adversarial profile and checks this; the rules below keep it true by design.

| Thing that varies | Worst case to design for |
| --- | --- |
| Star counts, commit counts, streak lengths, active days | 10-digit integers |
| Repo / language / company / location names | 40+ char strings with CJK / emoji |
| Number of active years | 20+ years (contribution history can start in 2008) |
| Contribution calendar weeks | 53 — not 52 — when the window spans a year transition |

- **Reserve columns.** When a card has `N` equal-width columns, treat `340 / N` as the hard limit for each column's widest element.
- **Right-aligned values** end at x=320 with nothing to their right.
- **Long strings get truncated, not wrapped**, with the rune-aware `truncate()` in `svg.go`: profile rows at 40, list names at 24 (26 without a dot), legend names at 14, the title at whatever fits beside its note.
- **Variable-count grids** (heatmap 7×N, by-year N bars) compute their geometry from the container width.
- **Tick labels** that would land near the right edge are skipped.
- **New text uses one of the four font sizes.** A new element that does not fit at its size needs a layout change, not a fifth size.

### Review checklist (before merging any card change)

Render the **dracula** theme against at least three profiles or synthetic fixtures:

1. **Tiny**: a brand-new account with 0 commits, 0 stars, 1 repo.
2. **Typical**: the author's profile (`tiennm99` via `demo/` regeneration).
3. **Adversarial**: seven-digit commit counts, 40-char repo / company / location names, 20 active years, 53-week span.

Then open every affected SVG at 1× and 2× zoom and verify:

- [ ] No `<text>`, `<rect>`, `<circle>`, `<line>`, or path coordinate exceeds `x=340` or `y=200`, or falls below `x=0` / `y=0`.
- [ ] No two elements overlap in a way that makes either unreadable.
- [ ] Right-aligned numbers don't collide with icons, dots, or bars.
- [ ] Peak-vs-dim highlighting still reads at a glance on light themes like `github` or `nord_bright`, not just dracula.

The `demo/<theme>/` gallery auto-regenerates on every push to `main`; use the last CI run as the dracula reference, and stress-test the adversarial case locally before pushing.

## Accessibility

- Contrast is the theme author's responsibility — we don't validate at runtime. Within a palette, data goes in `Text`, not `Muted` (see the role table).
- Tooltips (`<title>`) on heatmap cells, by-year bars and punch-card dots let screen readers announce counts.
- No motion, no `<animate>` elements — profile READMEs render statically.
