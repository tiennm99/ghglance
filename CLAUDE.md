# ghglance

A GitHub Action that renders GitHub profile cards as SVG, backed by a
single-binary Go CLI. The Action is the product. `main.go` parses flags and
fixes every other fetch setting → `internal/github` fetches →
`internal/card` renders → `internal/theme` supplies palettes.

## Adding or changing a knob

Keep the knob count small: a setting with one good value is a constant in
`main.go`, not an input. A new input or flag, or a changed default, is not
done when the code compiles. Every knob has a surface in five places, and a
change that lands in some but not all of them ships a half-wired feature or
a README that lies:

1. `main.go` — the CLI flag
2. `action.yml` — the matching Action input and its default
3. `entrypoint.sh` — the `INPUT_*` → flag translation
4. `README.md` — the Inputs table **and** the example workflow in the quick
   start
5. `docs/system-architecture.md` — when the knob changes the fetch pipeline
   or its query cost

The example workflow is the step most often missed, and it is what people
copy. Grep the input name across the repo before calling the change
complete; every hit that is a reference table or example should mention it.

## Behavior changes are user-visible

The Action is published to the Marketplace, so existing callers get whatever
their floating major tag (`@v4`) points at. A change that moves numbers on
already-rendered cards, or removes or renames an input or a theme, waits for the
next major. New themes follow the rule in `BACKLOG.md`. Releases are tag-driven:
first set `image:` in `action.yml` to `docker://ghcr.io/tiennm99/ghglance:X.Y.Z`
(the Action runs the image its release publishes, and `release.yml` refuses
a tag whose `action.yml` names another version), then push `vX.Y.Z`;
`release.yml` tests, builds and pushes the image, creates the GitHub release,
and force-moves the floating major tag named after `X`.

## Cards and the demo gallery

Adding a card means updating `internal/card/card.go`, the card table in
`README.md`, and the layout in `.github/workflows/demo.yml` — the demo
generator embeds a hardcoded list of SVGs, so a new card renders into every
theme directory but stays invisible in the gallery until it is added there.
Per-theme pages mirror the borderless two-per-line layout in the author's profile README at
`tiennm99/tiennm99`.

New text on a card uses one of the four font sizes in `internal/card/svg.go`
(`fontTitle`, `fontBody`, `fontNote`, `fontHero`); `TestOnlyFourFontSizes`
fails on any other. Build on the shared helpers there and in `bar_rows.go`,
and follow `docs/design-guidelines.md`.

## GitHub API constraints worth remembering

- `commitContributionsByRepository` caps at 100 repos per query and truncates
  silently. Contribution years are queried by quarter, and a saturated quarter
  is re-asked by month. Only widen windows with that ceiling in mind.
- `contributionCalendar` is clipped to the exact `from`/`to`, with no
  week-boundary spillover, so disjoint windows never double-count days.
- Request-saving paths (batched history pages, calendar-only old years) must
  give byte-identical cards. Each keeps the one-page-per-request path as its
  reference: the fake-based differential tests compare the two, and
  `live_equivalence_test.go` (`-tags live`) compares them on a real account
  before a release.
- Test files named `*_windows_test.go` (or any GOOS/GOARCH suffix) are
  silently excluded from the build on other platforms — `go test` reports
  "ok" while running nothing.
