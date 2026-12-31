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
| `fontNote` | 10 | The title note, axis ticks, dates, captions, detail lines, by-year row labels and totals, the unit in a donut |
| `fontHero` | 28 | Headline numbers, weight 700, `theme.Accent` |

The title is never shrunk: when it would run into the note it is truncated
to fit (`TestHeaderTruncatesBesideNote`). The note carries the period, the
timezone or a total, so titles carry no parentheses.

## Titles and notes

| Card | Title | Note |
| --- | --- | --- |
| profile-details | Display name (login when there is none) | `@login` when there is a name |
| stats | Stats | `all time` |
| languages-by-size | Languages by Size | `no forks` |
| most-commit-language | Languages by Commits | `last year` |
| contributions-heatmap | Contributions | `<total> · last year` |
| contributions-by-year | Contributions by Year | `since <first year>` |
| top-commit-repos | Top Repos by Commits | `public · last year` |
| top-starred-repos | Top Starred Repos | — |
| outside-prs | Outside PRs | `last year` |
| streak | Streak | `all time` |
| punch-card | Punch Card | `last year · UTC±X` |
| records | Records | `all time` |
| recent-focus | Recent Focus | `public · last 12 weeks` |
| notable-contributions | Notable Contributions | `last year` |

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
| 7 | recent-focus | notable-contributions |

Pair cards of the same form where one exists.

## Theme role mapping

A card has one main colour, one quiet one for words, and one that stands out.
Keep their shares far apart, so the eye knows where to go first:

| Role | Theme field | Used for |
| --- | --- | --- |
| Main | `Accent` and its `mixHex` shades | Chart shapes, headline numbers, the donut total, fallback slice colour |
| Quiet | `Text` | Every other word and number: labels, names, list values, percentages, title notes, captions, dates |
| Quiet | `Muted` | Axis lines and ticks, by-year row labels, icons, empty punch-card slots, the "Other" donut slice, empty-state placeholders. Never data |
| Stand-out | `Highlight` | The one thing a chart points out: the peak year, a record, the busiest hour, the months of the longest and current streak. Nothing else |
| | `Title` | Card title |
| | `Background` | Card fill, and the stroke that separates donut slices |
| | `Stroke` + `StrokeOpacity` | Card outline |

There are two themes, `dracula` and its light variant `alucard`. Both take
their colours from the [Dracula specification](https://draculatheme.com/spec)
unchanged: Purple is the accent, Pink the title and highlight, Foreground the
text, Comment the muted colour and Selection the outline. `TestPalettesAreReadable`
holds each palette to WCAG contrast. Language colours are data and stay as they are.

Cards MUST NOT hardcode colors outside these fields. If a new visual needs a shade, pick the closest existing field or a `mixHex` blend of two — don't extend the schema without a strong reason.

## Shared layouts

Most cards are built from four helpers, so the same element sits in the same
place on every card.

### Icon rows (`writeIconRows`: profile)

One Octicon (scaled to 12 px, `theme.Muted`) at x=20 and a `fontBody` label
in `theme.Text` at x=40, cut at the width of 40 Latin characters (about 24
CJK ones). Rows are 20 px apart from the
baseline the caller passes. The profile lists the filled-in fields (company,
location, website), then the join date (`Joined May 7, 2018`), centred under
its headline numbers: four rows start at y=124, and each missing row moves
the start down 10 px. Four rows under a number with a detail line start at
y=130, so the detail clears a long first row.

### Headline numbers (`writeHeroes`: profile, stats, outside PRs, streak, records)

Equal columns across the card (three columns of 113 px). Each column has the
`fontHero` number centred at y, a `fontBody` label in `theme.Text` 22 px
below, and an optional `fontNote` detail in `theme.Text` 40 px below. The
number sits at y=70 (`heroYTop`) with rows, a list or a chart under it. Stats
sets its own two rows (below). Streak
and records with no data have no chart, so theirs sits at y=100 (`heroY`).
Outside PRs formats numbers with `compactInt`, compact from 1,000; the other
cards use `heroInt`, in full below 100,000 and compact from there (`123k`).
Either way a number never outgrows its column.

- **Profile:** account age (`Years`, or `Months` or `Days` for a younger
  account), Repos, Followers. The age column goes when the join date is
  unknown. The detail is the exact figure, and only when the number above it
  is compacted.
- **Stats:** two rows of three, at y=66 and y=148, spread so a detail line
  stays with its own number: Contributions, Commits,
  PRs, then Issues, PR reviews, Stars. The numbers are all-time and the
  detail is the last-year figure (`1,234 last year`); stars have none.

- **Streak:** Current streak, Longest streak, Active days. Details are the
  streak's date range (`Jan 2–Dec 31` in the series' last year,
  `Dec 30–Jan 2` across New Year, `Mar 30–Sep 21 2025` when it ended in an
  earlier year, `2024–2026` from a year long) and
  `of N (P%)` for active days, where N counts from the first active day.
- **Records:** Best day (`Nov 17, 2026`), Best week (`from Nov 16, 2026`),
  Best month (`Nov 2026`). With no data each number is a dash.
- **Outside PRs:** Merged, Merge rate (merged ÷ decided, a dash when nothing
  is decided), Repos. The merge rate's detail is the counts behind it
  (`48 of 59`); Repos gets `in newest N` only when the per-repo list stops
  short of the merged count. Below them, the top 3 repos by merged PRs as
  dotless bar rows from y=132. Repos of hidden orgs print `(hidden repo)`.

### Bar rows (`writeBarRows`: top commit repos, top starred repos, outside PRs, notable contributions)

| Metric | Value |
| --- | --- |
| Row spacing | 20 px; first baseline y=55 on the full-height lists (up to 7 rows) |
| Bar | Behind the name: from x=20, 17 px tall, top 13 px above the baseline, up to 240 px wide, scaled to the list's largest value; at least 17 px beside a dot, so it ends past the dot, and 4 without |
| Bar fill | `barRowTint`: 22 % accent in the background, faint enough for the name on it |
| Dot | r=4 at x=29, language colour, or a `theme.Muted` ring of the same size for a repo with no language (`writeRepoDot`), since any filled colour could read as one; outside PRs draws none, since its dots would all share the accent |
| Name | `fontBody`, `theme.Text`, from x=39 truncated at 30 runes with a dot, from x=26 at 32 runes without, so it ends before x=260, where the longest bar does |
| Value | `fontBody` weight 600, `theme.Text`, right-aligned at x=320, at most 8 characters; star counts compact from 1,000 (`1.2k ★`) |

Both top lists show public repos only, so every name is one a visitor can
open; repos of orgs whose membership the user keeps private are left out.
Notable contributions sorts the outside-PRs repos by stars, ties by name, and
leaves out 0-star repos and repos of hidden orgs. It does not mask the latter
as `(hidden repo)`, because a star count can identify a repo. When that leaves
no row, the card says `No starred projects to show.`, which is true whatever
was left out; `No merged outside PRs in the last year.` is only for a merged
count of 0.

### Empty state (`writeEmpty`)

A card with no data prints one `fontBody` placeholder in `theme.Muted`,
centred in the body (x=170, y=119).

## Card-specific layouts

### Donut cards (languages by size, languages by commits)

| Metric | Value |
| --- | --- |
| Donut centre | `(255, 111)`, level with the legend's middle |
| Radii | outer 57, inner 39 |
| Hole | The total behind the percentages: a `fontHero` value in `theme.Accent` at y=117 (at most 4 characters) over its `fontNote` unit in `theme.Text` at y=131. Code size in decimal units (`24` / `MB of code`), or `compactInt` commits (`8.7k` / `commits`). Empty when the total is 0 |
| Entries | 7 rows max, "Other" inclusive (6 named + "Other" when there is a tail) |
| Slice stroke | `theme.Background`, 1.5 px |
| Legend | From (20, 55), 20 px rows: an 8 px circle in the language colour (like the repo dots), the name in `theme.Text` from x=34, in full up to 16 runes and cut at 14 beyond, and the bold `theme.Text` percentage right-aligned at x=175 |

Language colors come from linguist via GraphQL. Missing colors fall back to `theme.Accent`; the folded "Other" slice uses `theme.Muted`, since the accent can match a real language's colour. Percentages are whole numbers; a nonzero share below 1 % prints `<1%`.

With **one slice, or one above 99.99 %**, the renderer emits one stroked `<circle>` (r=48, stroke 18, the same ring) instead of a pie arc, because SVG's `A` command from point P back to the same P draws nothing, and two points that round to the same coordinates are P to P (`TestDonutSingleSlice`, `TestDonutNearlyFullSlice`). It is a stroke, not a disc covered by a background-coloured circle, so nothing is painted behind its text.

### Heatmap (contributions-heatmap)

| Metric | Value |
| --- | --- |
| Layout | **Two stacked halves** of ~27 weeks each at 8 × 8 cells with a 1 px gap. A single row of 53 weeks would force 4 × 4 cells |
| Position | Centred: `leftPad 60` for the weekday labels plus 27 weeks; top half at y=52, the second half 13 px below it |
| Cell colour | 5-step ramp `mixHex(Background, Accent, r)` for `r` = 0.12, 0.25, 0.5, 0.75, 1. Empty days get the faint first step, never the bare background; active days are split at the quartiles of the active days' counts, as GitHub does, each bound kept below the busiest count, so every day tied for the busiest gets the full accent |
| Weekday labels | Rows 1, 3, 5, right-aligned in the left gutter; row 0 = `-start-of-week` (default Sunday) |
| Month labels | Above the first week holding a 1st-of-month; skipped past x=320 |
| Hover | `<title>YYYY-MM-DD — N</title>` per cell |

The year total is in the title note, not beside the grid.

### Year by month grid (contributions-by-year)

| Metric | Value |
| --- | --- |
| Rows | One per year in the series, ascending, zero years included. Row pitch is 130 px shared by the years, at most 16 px (26 px up to 4 years), and the block is centred in y 58 to 188 |
| Month cells | 13 px wide every 14 px from x=53, 1 px shorter than the row. Same 5-step ramp as the heatmap, split at the quartiles of the active months' totals, so one very busy year does not flatten the others. Months outside the series, such as future ones, get no cell |
| Month initials | `J F M …` centred over the cells, 4 px above the grid |
| Total bar | `x ∈ [228, 282]` on a 15 % ghost track, scaled to the peak year: `theme.Highlight` for the peak, `mixHex(Background, Accent, 0.55)` for the rest, at least 2 px for any year with a contribution |
| Printed total | `compactInt`, `fontNote`, right-aligned at x=320, weight 600 for the peak year |
| Row labels | The year at x=20 and the total print together: on every row from 11 px tall (up to 11 years), then every second, then every third, then as many as keep labels 10 px apart (from 40 years), counted back from the last year so it always shows. The peak year is labelled too, in place of any label within 10 px of it, unless the last year's is that close |
| Hover | `<title>YYYY-MM — N</title>` per cell, `<title>YYYY — N contributions</title>` per year bar |

### Punch card

Weekday × hour dots from (48, 48), 11.6 px across and 17 px down; dot area
scales with the slot's commit count, and its shade is
`mixHex(Background, Accent, r)` for `r` = 0.4, 0.6, 0.8, 1 by the quartile of
the active slots' counts; the busiest slot gets `theme.Highlight`. Empty
slots get a 1 px `theme.Muted` dot. Hour ticks every 3 h. One centred
`fontNote` caption at y=190 names the busiest slot and the total
(`Busiest: Mon 16:00 · 151 of 304 commits`, ties to the first slot in display
order).

### Active-days chart (streak)

| Metric | Value |
| --- | --- |
| Bins | One bar per calendar month from the first active day to the end of the series; calendar quarters past 120 months. The bins add up to the card's active days and total |
| Position | Centred: `min(24, 300 / bins)` px per bin, so 13 bins or more fill x 20 to 320, and the axis is as long as the bins |
| Bars | Standing on y=164. Height is the share of the bin's days that were active, 42 px for all of them and at least 2 px for any; a bin with none has no bar |
| Bar fill | `theme.Highlight` for bins touching the longest or the current streak; `mixHex(Background, Accent, 0.55)` for the rest |
| Year labels | y=176, centred on the left edge of the bin that opens the year; every 1, 2, 3 or 5 years so they stay 28 px apart, and left out near the margins. When none fits, the first month (`Jan 2006`) prints at the first bin |
| Caption | `Days active per month · streaks highlighted` (or `per quarter`) at y=190 |

### Record charts (records)

Under each headline number, up to 13 bars show the record among its
neighbouring days, weeks or months, scaled to the record. The record sits in
the middle unless it is near either end of the series.

| Metric | Value |
| --- | --- |
| Bars | 5 px wide every 6 px, centred under the number however many there are, standing on y=172, 46 px tall for the record and at least 2 px |
| Bar fill | `theme.Highlight` for the record; `mixHex(Background, Accent, 0.4)` for the others, 0.15 for periods with nothing |
| Caption | `typical day 24` at y=188: the median of the periods with a contribution, leaving out an unfinished last week or month. Left out below 5 such periods |

### Weekly rows (recent-focus)

| Metric | Value |
| --- | --- |
| Rows | Up to 7 public repos at y=55, 20 px apart, by commits in the last 12 weeks; private repos and repos of hidden orgs are left out |
| Name | Language dot at x=24, drawn as in the bar rows; name from x=34 truncated at 20 runes. An `owner/name` over 20 cuts the owner first (`kubernet…/kubernetes`), so the repo stays readable |
| Bars | 12 weekly bars, oldest first, 6 px wide every 7 px from x=186, standing on the baseline. Each row scales to its own busiest week (12 px); a week with none gets a 1 px stub in `mixHex(Background, Accent, 0.25)` |
| Total | Right-aligned at x=320 through `heroInt`: in full below 100,000 and compact from there, because a longer number would run into the bars. A `+` follows when the commit sample ended inside the 12 weeks (`500+`) |

## Icons

- Sourced from [Primer Octicons](https://primer.style/octicons/) 16×16 set.
- Stored as raw `<path d="…"/>` strings in `internal/card/icons.go`.
- Rendered by `writeIconRows` inside `<g transform="translate(x,y) scale(0.75)">`, scaled to the 12 px row.

Add new icons by copying the `<path>` from Octicons and appending to `icons.go`. Keep them to the same 16×16 viewBox so the existing scale math applies.

## Fit-the-frame invariant (MUST hold before release)

Every card MUST render entirely inside the 340 × 200 frame **for every profile the card can encounter**, not just the author's. `TestCardsFitFrame` renders every card against an empty, a tiny and an adversarial profile and checks this; the rules below keep it true by design.

| Thing that varies | Worst case to design for |
| --- | --- |
| Star counts, commit counts, streak lengths, active days | 10-digit integers |
| Repo / language / company / location names | 40+ char strings with CJK / emoji |
| Number of active years | 20+ years (contribution history can start in 2008) |
| Contribution calendar weeks | 53 — not 52 — when the window spans a year transition |

- **Reserve columns.** When a card has `N` equal-width columns, treat `340 / N` as the hard limit for each column's widest element.
- **Right-aligned values** end at x=320 with nothing to their right.
- **Long strings get truncated, not wrapped.** Free text (the title, the profile rows) goes through `truncateWidth()`, which counts CJK characters and emoji as 1 em and the rest as 0.6 em. Repo and language names go through `truncate()`, which counts runes: list names at 30 (32 without a dot, 20 on recent-focus), legend names over 16 at 14.
- **Variable-count grids** (heatmap 7×N, by-year N rows, streak N bars) compute their geometry from the space they have.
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
- [ ] Peak-vs-dim highlighting still reads at a glance on `alucard` as well as `dracula`.

The `demo/<theme>/` gallery auto-regenerates on every push to `main`; use the last CI run as the dracula reference, and stress-test the adversarial case locally before pushing.

## Accessibility

- `TestPalettesAreReadable` keeps words and numbers at 4.5:1, on the tinted bars too, and marks and axis labels at 3:1. Data goes in `Text`, not `Muted` (see the role table).
- A README embeds a card with `<img>`, so a screen reader gets only its `alt`: describe what the card shows, not its file name. The `<title>` tooltips on heatmap cells, by-year cells and bars, and punch-card dots work only when the SVG is opened on its own.
- No motion, no `<animate>` elements — profile READMEs render statically.
