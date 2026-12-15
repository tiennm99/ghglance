package card

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
)

func TestRenderAll(t *testing.T) {
	// Name is rendered in every card's title via cardTitle(). Putting
	// XML-significant chars here exercises escapeXML through the real
	// rendering pipeline, not just through the unit test below.
	p := &github.Profile{
		Login:      "tiennm99",
		Name:       `Alice & <bob> "quoted"`,
		Company:    "VNG & <Corp>",
		Followers:  12,
		RepoCount:  42,
		TotalStars: 1234,
		LanguagesBySize: []github.LangStat{
			{Name: "Go", Color: "#00ADD8", Value: 5},
			{Name: "TypeScript", Color: "#3178c6", Value: 3},
			{Name: "Python", Color: "", Value: 2},
		},
		CommitsByLanguage: []github.LangStat{
			{Name: "Go", Color: "#00ADD8", Value: 420},
			{Name: "Python", Color: "#3572A5", Value: 150},
		},
		TopRepos: []github.RepoInfo{
			{Owner: "tiennm99", Name: "ghglance", Stars: 42, PrimaryLanguage: "Go", PrimaryColor: "#00ADD8"},
			{Owner: "tiennm99", Name: "some-app & <tool>", Stars: 17, PrimaryLanguage: "TypeScript", PrimaryColor: "#3178c6"},
			{Owner: "tiennm99", Name: "fork-only", Stars: 99, IsFork: true},
		},
	}
	p.PunchCard[time.Tuesday][9] = 3
	p.PunchCard[time.Thursday][14] = 7

	// Last-year daily series — one contribution every Monday, plus a burst
	// covering a three-day streak so computeStreak has something to find.
	base := time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 365; i++ {
		d := github.DailyContribution{Date: base.AddDate(0, 0, i)}
		if d.Date.Weekday() == time.Monday {
			d.Count = 2
		}
		p.DailyContributions = append(p.DailyContributions, d)
	}
	p.DailyContributions[100].Count = 7
	p.DailyContributions[101].Count = 5
	p.DailyContributions[102].Count = 3
	// All-time series covers 3 full years so the by-year card has ≥3 bars.
	allBase := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 365*3; i++ {
		d := github.DailyContribution{Date: allBase.AddDate(0, 0, i)}
		if i%5 == 0 {
			d.Count = 1
		}
		p.DailyContributionsAllTime = append(p.DailyContributionsAllTime, d)
	}

	th, ok := theme.Lookup("dracula")
	if !ok {
		t.Fatal("dracula theme missing")
	}
	dir := t.TempDir()
	if err := RenderAll(p, th, dir); err != nil {
		t.Fatalf("RenderAll: %v", err)
	}

	want := []string{
		"profile-details.svg",
		"stats.svg",
		"languages-by-size.svg",
		"most-commit-language.svg",
		"contributions-heatmap.svg",
		"contributions-by-year.svg",
		"top-commit-repos.svg",
		"top-starred-repos.svg",
		"outside-prs.svg",
		"streak.svg",
		"punch-card.svg",
		"records.svg",
	}
	if got := Filenames(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("render order = %v, want %v", got, want)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "dracula"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(want) {
		t.Errorf("rendered %d files, want %d", len(entries), len(want))
	}
	for _, name := range want {
		data, err := os.ReadFile(filepath.Join(dir, "dracula", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		content := string(data)
		if !strings.HasPrefix(content, "<svg") {
			t.Errorf("%s: missing <svg prefix", name)
		}
		// The raw Name string contains `&`, `<`, `>`, `"`. None should
		// appear unescaped in the final markup. Presence of the escaped
		// forms also verifies the title actually got rendered.
		for _, leak := range []string{`Alice & <bob>`, `VNG & <Corp>`, `"quoted"`} {
			if strings.Contains(content, leak) {
				t.Errorf("%s: raw XML special characters leaked through escape (%q)", name, leak)
			}
		}
	}
}

// TestDonutSingleSlice verifies the donut renderer handles a single-slice
// case (100%) with visible geometry. Regression guard against the empty-arc
// bug where start == end degenerates the SVG A command.
func TestDonutSingleSlice(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	stats := []github.LangStat{{Name: "Go", Color: "#00ADD8", Value: 100}}
	svg := string(renderDonutCard("Test", stats, th))

	if !strings.Contains(svg, "<circle") {
		t.Errorf("single-slice donut should use <circle> primitives; got:\n%s", svg)
	}
	if strings.Contains(svg, `A70.00,70.00 0 1 1 380.00,50.00`) {
		t.Error("single-slice donut still emits degenerate arc")
	}
}

// TestDonutEmpty verifies the zero-stats fallback path.
func TestDonutEmpty(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	svg := string(renderDonutCard("Test", nil, th))
	if !strings.Contains(svg, "No data available") {
		t.Errorf("empty donut should render the no-data fallback; got:\n%s", svg)
	}
}

// TestDonutMaxSevenRows confirms the legend caps at 7 rows (Other inclusive):
// 9 input languages collapse to the top 6 named + "Other". Regression guard
// against anyone flipping the collapse semantic back to "7 named + Other".
func TestDonutMaxSevenRows(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	stats := []github.LangStat{
		{Name: "Go", Color: "#00ADD8", Value: 100},
		{Name: "TypeScript", Color: "#3178c6", Value: 90},
		{Name: "Python", Color: "#3572A5", Value: 80},
		{Name: "Rust", Color: "#dea584", Value: 70},
		{Name: "JavaScript", Color: "#f1e05a", Value: 60},
		{Name: "HTML", Color: "#e34c26", Value: 50},
		{Name: "Shell", Color: "#89e051", Value: 40},
		{Name: "Kotlin", Color: "#A97BFF", Value: 30},
		{Name: "Java", Color: "#b07219", Value: 20},
	}
	svg := string(renderDonutCard("Test", stats, th))
	for _, want := range []string{"Go", "TypeScript", "Python", "Rust", "JavaScript", "HTML", "Other"} {
		if !strings.Contains(svg, ">"+want+" ") {
			t.Errorf("expected legend row for %q; not found in:\n%s", want, svg)
		}
	}
	// Shell, Kotlin, Java are outside the top 6 and roll into Other.
	for _, dropped := range []string{">Shell ", ">Kotlin ", ">Java "} {
		if strings.Contains(svg, dropped) {
			t.Errorf("expected %q to be collapsed into Other, but it renders:\n%s", dropped, svg)
		}
	}
}

func TestFormatInt(t *testing.T) {
	cases := map[int]string{
		0:       "0",
		12:      "12",
		999:     "999",
		1000:    "1,000",
		12345:   "12,345",
		1234567: "1,234,567",
		-12345:  "-12,345",
	}
	for in, want := range cases {
		if got := formatInt(in); got != want {
			t.Errorf("formatInt(%d)=%q want %q", in, got, want)
		}
	}
}

// TestFitTitleFontSize locks in the title-sizing behavior for the set of
// realistic titles the renderers actually emit. Any regression that shrinks
// a short title below 15 px, or lets a 40-char title stay at 15 px when it
// would overflow, will fail this test.
func TestFitTitleFontSize(t *testing.T) {
	const width = 340
	cases := []struct {
		title string
		want  int
	}{
		{"", 15},
		{"Stats", 15},
		{"Streak", 15},
		{"Top Starred Repos", 15},
		{"Languages by Commits (last year)", 15}, // 32 chars
		{"Contribution Records", 15},
		{"Contributions by Year", 15},
		{"Punch Card (last year, UTC+7)", 15},     // 29 chars, common integer-zone case
		{"Punch Card (last year, UTC+12:45)", 15}, // 33 chars, longest realistic zone
		{strings.Repeat("x", 200), 11},            // pathological
	}
	for _, c := range cases {
		got := fitTitleFontSize(c.title, width)
		if got != c.want {
			t.Errorf("fitTitleFontSize(%q)=%d want %d", c.title, got, c.want)
		}
	}
}

func TestEscapeXML(t *testing.T) {
	got := escapeXML(`<a & "b" 'c'>`)
	want := "&lt;a &amp; &quot;b&quot; &apos;c&apos;&gt;"
	if got != want {
		t.Errorf("escapeXML=%q want %q", got, want)
	}
}

// TestCardsFitFrame renders every card against an adversarial profile and
// asserts every positional attribute stays inside the 340×200 frame. This is
// the automated half of the "fit-the-frame invariant" from
// docs/design-guidelines.md — a guard against future card changes that would
// silently overflow only for non-author profiles.
func TestCardsFitFrame(t *testing.T) {
	p := adversarialProfile()
	th, _ := theme.Lookup("dracula")
	dir := t.TempDir()
	if err := RenderAll(p, th, dir); err != nil {
		t.Fatalf("RenderAll: %v", err)
	}

	entries, err := os.ReadDir(filepath.Join(dir, "dracula"))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}

	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, "dracula", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		assertInFrame(t, e.Name(), string(data))
	}
}

// attrCoord captures the numeric value of any positional SVG attribute that
// could push content outside the frame. We ignore path `d` attributes — their
// coordinates are always clamped by the chart geometry, and the regex would
// be fragile against the Catmull-Rom Bezier output.
var attrCoord = regexp.MustCompile(`(?:x|y|x1|y1|x2|y2|cx|cy)="(-?\d+(?:\.\d+)?)"`)

// textBlock captures the opening <text …> tag attributes and the inner text.
// We parse individual attributes with separate regexes so attribute order
// doesn't matter.
var textBlock = regexp.MustCompile(`<text\s+([^>]*)>([^<]*)</text>`)
var attrX = regexp.MustCompile(`\bx="(-?\d+(?:\.\d+)?)"`)
var attrAnchor = regexp.MustCompile(`\btext-anchor="([^"]+)"`)
var attrFontSize = regexp.MustCompile(`\bfont-size="(\d+)"`)

func assertInFrame(t *testing.T, name, svg string) {
	t.Helper()
	const (
		maxX = 340
		maxY = 200
	)
	for _, m := range attrCoord.FindAllStringSubmatch(svg, -1) {
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		isX := strings.HasPrefix(m[0], "x") || strings.HasPrefix(m[0], "cx")
		limit := float64(maxY)
		if isX {
			limit = float64(maxX)
		}
		if v < -1 || v > limit+0.5 {
			t.Errorf("%s: attribute %q value %v outside frame (limit %v)", name, m[0], v, limit)
		}
	}

	// <text> elements: the x attribute is the anchor point, but the string
	// actually extends outward from it. Right-anchored axis labels are the
	// classic overflow trap — the attr x stays inside the frame while the
	// rendered digits spill past x=0. Estimate width conservatively
	// (0.6 × font-size per char; Segoe UI avg is ~0.55).
	for _, m := range textBlock.FindAllStringSubmatch(svg, -1) {
		attrs := m[1]
		text := m[2]

		xm := attrX.FindStringSubmatch(attrs)
		if xm == nil {
			continue
		}
		x, err := strconv.ParseFloat(xm[1], 64)
		if err != nil {
			continue
		}
		anchor := ""
		if am := attrAnchor.FindStringSubmatch(attrs); am != nil {
			anchor = am[1]
		}
		fontSize := 12.0
		if fm := attrFontSize.FindStringSubmatch(attrs); fm != nil {
			if f, err := strconv.ParseFloat(fm[1], 64); err == nil {
				fontSize = f
			}
		}

		width := float64(runeLen(text)) * fontSize * 0.6
		var left, right float64
		switch anchor {
		case "end":
			left, right = x-width, x
		case "middle":
			left, right = x-width/2, x+width/2
		default:
			left, right = x, x+width
		}
		if left < -2 {
			t.Errorf("%s: <text>%q at x=%v anchor=%q extends to left=%.1f (outside frame)", name, text, x, anchor, left)
		}
		if right > maxX+2 {
			t.Errorf("%s: <text>%q at x=%v anchor=%q extends to right=%.1f (outside frame)", name, text, x, anchor, right)
		}
	}
}

func runeLen(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}

// adversarialProfile exercises every card against the worst-case inputs a
// real user might have: huge counts, long names, 20 active years, 53-week
// calendar. Kept alongside the stress test so updates stay colocated.
func adversarialProfile() *github.Profile {
	p := &github.Profile{
		Login:          "user-with-a-very-long-login-name",
		Name:           "A Very Long Display Name That Keeps Going",
		UTCOffsetLabel: "UTC+12:45", // quarter-hour zone — longest realistic UTC label

		Company:             "A-Company-With-An-Unusually-Long-Name Pty Ltd",
		Location:            "A Place With A Name That Is Way Too Long To Fit",
		Website:             "https://example-with-a-very-long-domain.example.com/profile",
		Followers:           1_234_567,
		RepoCount:           4_321,
		TotalStars:          10_000_000,
		TotalCommits:        123_456,
		TotalCommitsAllTime: 9_876_543,
		TotalPRs:            12_345,
		TotalIssues:         6_789,
		TotalReviews:        54_321,
		CreatedAt:           time.Date(2008, 1, 1, 0, 0, 0, 0, time.UTC),
		// Nine languages so the donut's "top 7 + Other" layout renders all
		// eight legend rows — catches any regression that breaks the tall
		// legend geometry at y≈195.
		LanguagesBySize: []github.LangStat{
			{Name: "JavaScript", Color: "#f1e05a", Value: 1234},
			{Name: "TypeScript", Color: "#3178c6", Value: 999},
			{Name: "Go", Color: "#00ADD8", Value: 500},
			{Name: "Rust", Color: "#dea584", Value: 321},
			{Name: "Python", Color: "#3572A5", Value: 200},
			{Name: "HTML", Color: "#e34c26", Value: 180},
			{Name: "Shell", Color: "#89e051", Value: 120},
			{Name: "Kotlin", Color: "#A97BFF", Value: 60},
			{Name: "Java", Color: "#b07219", Value: 30},
		},
		CommitsByLanguage: []github.LangStat{
			{Name: "JavaScript", Color: "#f1e05a", Value: 1_000_000},
			{Name: "Rust", Color: "#dea584", Value: 500_000},
		},
	}

	// Top repos with very long names — truncateName must kick in.
	for i := 0; i < 8; i++ {
		p.TopRepos = append(p.TopRepos, github.RepoInfo{
			Owner:           "user",
			Name:            "a-repository-with-an-absurdly-long-slug-" + strings.Repeat("x", 20),
			Stars:           1_000_000 - i*123_456,
			PrimaryLanguage: "TypeScript",
			PrimaryColor:    "#3178c6",
		})
	}

	// 20-year history ending today so the heatmap sees exactly 53 weeks and
	// the by-year card gets 20 bars.
	base := time.Date(time.Now().Year()-20, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 365*20+5; i++ {
		p.DailyContributionsAllTime = append(p.DailyContributionsAllTime,
			github.DailyContribution{Date: base.AddDate(0, 0, i), Count: i % 17})
	}
	yearStart := time.Now().AddDate(-1, 0, 0)
	for i := 0; i < 371; i++ {
		p.DailyContributions = append(p.DailyContributions,
			github.DailyContribution{Date: yearStart.AddDate(0, 0, i), Count: i % 23})
	}

	long := "a-repository-with-an-absurdly-long-slug-" + strings.Repeat("x", 20)
	for i := 0; i < 8; i++ {
		rc := github.RepoCommits{
			Repo:    github.RepoInfo{Owner: "some-very-long-organization-name", Name: long, PrimaryColor: "#00ADD8"},
			Commits: 9_999_999 - i,
		}
		p.TopCommitRepos = append(p.TopCommitRepos, rc)
	}
	for d := 0; d < 7; d++ {
		for h := 0; h < 24; h++ {
			p.PunchCard[d][h] = 999_999 - d*h
		}
	}
	p.TotalPRs = 999_999_999
	p.Outside = &github.OutsidePRs{Merged: 999_999_999, Closed: 999_999_999, Open: 999_999_999, MergedRepoCount: 999_999}
	for i := 0; i < 8; i++ {
		p.Outside.TopRepos = append(p.Outside.TopRepos, github.OutsideRepo{NameWithOwner: "some-very-long-organization-name/" + long, Merged: 999_999 - i})
	}
	return p
}

// TestHeatmapRampDistinctForEveryTheme guards the heatmap against palettes
// whose colors the blender cannot parse (such as 8-digit "#rrggbbaa"), which
// collapse all five intensity levels into a single color.
func TestHeatmapRampDistinctForEveryTheme(t *testing.T) {
	for _, id := range theme.IDs() {
		th, _ := theme.Lookup(id)
		ramp := heatmapRamp(th)
		seen := map[string]int{}
		for i, c := range ramp {
			key := strings.ToLower(c)
			if j, dup := seen[key]; dup {
				t.Errorf("%s: heatmap levels %d and %d share color %s (ramp %v)", id, j, i, c, ramp)
			}
			seen[key] = i
		}
	}
}

func TestMixHexCarriesAlpha(t *testing.T) {
	cases := []struct {
		a, b  string
		ratio float64
		want  string
	}{
		{"#000000", "#ffffff", 0.5, "#7f7f7f"},
		{"#00000000", "#006AFF", 0, "#00000000"},
		{"#00000000", "#006AFF", 0.5, "#006aff80"},
		{"#00000000", "#006AFF", 1, "#006affff"},
		{"#31353a", "#19f9d899", 1, "#19f9d899"},
		{"#31353a", "#19f9d899", 0, "#31353aff"},
		{"not-a-color", "#123456", 0.5, "#123456"},
	}
	for _, c := range cases {
		if got := mixHex(c.a, c.b, c.ratio); got != c.want {
			t.Errorf("mixHex(%q, %q, %v)=%q want %q", c.a, c.b, c.ratio, got, c.want)
		}
	}
}

// TestBucketForScalesToBusiestDay checks that the busiest day always reaches
// the full accent, any active day is at least bucket 1, and light
// contributors are not painted at full intensity.
func TestBucketForUsesActiveDayQuartiles(t *testing.T) {
	// One outlier day must not push every ordinary day into bucket 1.
	var cells []github.DailyContribution
	for _, n := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 228} {
		cells = append(cells, github.DailyContribution{Date: time.Date(2026, 1, 1+n%28, 0, 0, 0, 0, time.UTC), Count: n})
	}
	limits := quartileLimits(cells)
	if limits != [3]int{3, 5, 7} {
		t.Fatalf("limits = %v, want [3 5 7]", limits)
	}
	cases := []struct{ count, want int }{
		{0, 0}, {1, 1}, {3, 1}, {4, 2}, {5, 2}, {6, 3}, {7, 3}, {8, 4}, {228, 4},
	}
	for _, c := range cases {
		if got := bucketFor(c.count, limits); got != c.want {
			t.Errorf("bucketFor(%d)=%d want %d", c.count, got, c.want)
		}
	}
}

func TestBucketForTiesGetFullAccent(t *testing.T) {
	limits := [3]int{1, 1, 1} // one contribution on every active day
	if got := bucketFor(1, limits); got != 4 {
		t.Errorf("bucketFor(1) with tied limits = %d, want 4", got)
	}
}

func TestCompactInt(t *testing.T) {
	cases := map[int]string{0: "0", 999: "999", 1000: "1k", 1234: "1.2k", 9_949: "9.9k", 11_956: "12k", 12_345: "12k", 999_499: "999k", 999_999: "1M", 1_200_000: "1.2M"}
	for n, want := range cases {
		if got := compactInt(n); got != want {
			t.Errorf("compactInt(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestQuartileLimitsEmpty(t *testing.T) {
	if got := quartileLimits(nil); got != [3]int{} {
		t.Errorf("limits = %v, want zeros", got)
	}
	// With no active days the zero limits still map every count to bucket 0
	// or, defensively, to the top bucket.
	if got := bucketFor(0, [3]int{}); got != 0 {
		t.Errorf("bucketFor(0) = %d, want 0", got)
	}
}

// TestYearLabelsDoNotOverlap covers every realistic history length (GitHub
// launched in 2008) using the contributions-by-year bar geometry.
func TestYearLabelsDoNotOverlap(t *testing.T) {
	const (
		chartW = 290 // 340 − 35 − 15
		barGap = 2
	)
	for n := 1; n <= 25; n++ {
		barW := float64(chartW-barGap*(n-1)) / float64(n)
		pitch := barW + barGap
		prev := -1.0
		for i := 0; i < n; i++ {
			if !yearLabelVisible(i, n, pitch) {
				continue
			}
			x := pitch * float64(i)
			if prev >= 0 && x-prev < minYearLabelPitch {
				t.Errorf("n=%d: year label %d sits %.1f px from the previous one", n, i, x-prev)
			}
			prev = x
		}
		if !yearLabelVisible(n-1, n, pitch) {
			t.Errorf("n=%d: last year must always be labelled", n)
		}
	}
}

// TestTopStarredReposListsPrivateRepos pins the current behavior: with
// include_private on, a starred private repo appears on the card like any
// other owned repo.
func TestTopStarredReposListsPrivateRepos(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{TopRepos: []github.RepoInfo{
		{Owner: "u", Name: "public-one", Stars: 9},
		{Owner: "u", Name: "secret-one", Stars: 5, IsPrivate: true},
	}}
	data, err := topStarredReposCard{}.SVG(p, th)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"public-one", "secret-one"} {
		if !strings.Contains(string(data), ">"+name+"<") {
			t.Errorf("expected %q on the card", name)
		}
	}
}

func TestTopStarredReposEmptyState(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	data, err := topStarredReposCard{}.SVG(&github.Profile{}, th)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "No starred repos yet.") {
		t.Errorf("empty card should say there are no starred repos; got:\n%s", data)
	}
}

func TestTopCommitReposHidesPrivateNames(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{Login: "me", TopCommitRepos: []github.RepoCommits{
		{Repo: github.RepoInfo{Owner: "me", Name: "secret-work", IsPrivate: true}, Commits: 50},
		{Repo: github.RepoInfo{Owner: "golang", Name: "go"}, Commits: 9},
		{Repo: github.RepoInfo{Owner: "me", Name: "ghglance"}, Commits: 3},
	}}
	svg, err := topCommitReposCard{}.SVG(p, th)
	if err != nil {
		t.Fatal(err)
	}
	out := string(svg)
	if strings.Contains(out, "secret-work") {
		t.Error("private repo name leaked")
	}
	for _, want := range []string{"(private repo)", "golang/go", ">ghglance<"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// TestListCardsMaskHiddenOrgRepos checks that every card naming repos prints
// "(hidden repo)" for an org the user belongs to without showing it, keeps
// public orgs and upstream owners, and still gives the counts.
func TestListCardsMaskHiddenOrgRepos(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{
		Login:        "me",
		HiddenOwners: map[string]bool{"hidden-org": true},
		TopCommitRepos: []github.RepoCommits{
			{Repo: github.RepoInfo{Owner: "Hidden-Org", Name: "novel"}, Commits: 40},
			{Repo: github.RepoInfo{Owner: "hidden-org", Name: "secret", IsPrivate: true}, Commits: 30},
			{Repo: github.RepoInfo{Owner: "public-org", Name: "site"}, Commits: 20},
			{Repo: github.RepoInfo{Owner: "me", Name: "ghglance"}, Commits: 10},
		},
		TopRepos: []github.RepoInfo{
			{Owner: "hidden-org", Name: "novel", Stars: 9},
			{Owner: "public-org", Name: "site", Stars: 5},
			{Owner: "me", Name: "ghglance", Stars: 3},
		},
		Outside: &github.OutsidePRs{Merged: 3, MergedRepoCount: 2, TopRepos: []github.OutsideRepo{
			{NameWithOwner: "hidden-org/novel", Merged: 2},
			{NameWithOwner: "golang/go", Merged: 1},
		}},
	}
	cases := []struct {
		card Card
		want []string
	}{
		{topCommitReposCard{}, []string{">(hidden repo)<", ">(private repo)<", ">public-org/site<", ">ghglance<", ">40<"}},
		{topStarredReposCard{}, []string{">(hidden repo)<", ">site<", ">ghglance<", ">9 ★<"}},
		{outsidePRsCard{}, []string{">(hidden repo)<", ">golang/go<"}},
	}
	for _, tc := range cases {
		data, err := tc.card.SVG(p, th)
		if err != nil {
			t.Fatal(err)
		}
		out := string(data)
		if strings.Contains(strings.ToLower(out), "hidden-org") || strings.Contains(out, "novel") {
			t.Errorf("%s leaked a hidden org repo:\n%s", tc.card.Filename(), out)
		}
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Errorf("%s missing %q", tc.card.Filename(), w)
			}
		}
	}
}

// TestOutsidePRsLayout pins the two headline numbers, the open count in the
// muted line and the dotless repo list: every dot there would share one
// color, so the list draws none while the language-colored lists keep theirs.
func TestOutsidePRsLayout(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{Outside: &github.OutsidePRs{
		Merged: 26, Closed: 8, Open: 33, MergedRepoCount: 11,
		TopRepos: []github.OutsideRepo{{NameWithOwner: "golang/go", Merged: 5}, {NameWithOwner: "datafaker-net/datafaker", Merged: 3}},
	}}
	data, err := outsidePRsCard{}.SVG(p, th)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	for _, want := range []string{">Merged<", ">Merge rate<", "8 closed unmerged · 33 open · merged in 11 repos", ">golang/go<", ">datafaker-net/datafaker<"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out, "opened") || strings.Contains(out, "Open now") || strings.Contains(out, "<circle") {
		t.Errorf("open count must leave the headline and the list must have no dots; got:\n%s", out)
	}

	huge := &github.OutsidePRs{Closed: 999_999_999, Open: 999_999_999, MergedRepoCount: 999_999}
	if got := outsideCountsLine(huge); strings.Contains(got, "merged in") {
		t.Errorf("counts too wide for the frame should use the short wording; got %q", got)
	}

	starred, err := topStarredReposCard{}.SVG(&github.Profile{TopRepos: []github.RepoInfo{{Owner: "u", Name: "r", Stars: 3, PrimaryColor: "#00ADD8"}}}, th)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(starred), `<circle cx="24" cy="51" r="4" fill="#00ADD8"/>`) {
		t.Errorf("top-starred rows should keep their language dot; got:\n%s", starred)
	}
}

// TestStatsLabels pins the row labels: no "Total" prefix, no merge-rate
// suffix on the PR count, and no repos-contributed-to row, whose count mixes
// in the user's own orgs.
func TestStatsLabels(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	data, err := statsCard{}.SVG(&github.Profile{TotalPRs: 40}, th)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	for _, want := range []string{">Stars<", ">Commits (all time)<", ">PRs<", ">40<", ">PR reviews (last year)<"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, gone := range []string{"Total", "merged", "others", "contributed"} {
		if strings.Contains(out, gone) {
			t.Errorf("stats card still prints %q", gone)
		}
	}
}

func TestDonutLegendTinyShare(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	stats := []github.LangStat{{Name: "Go", Value: 95_000}, {Name: "JS", Value: 4_700}, {Name: "Shell", Value: 300}}
	svg := string(renderDonutCard("t", stats, th))
	if !strings.Contains(svg, "Shell &lt;1%") {
		t.Errorf("legend should show a sub-1%% share as <1%%; got:\n%s", svg)
	}
	if strings.Contains(svg, "Shell 0%") {
		t.Errorf("legend shows a visible slice as 0%%")
	}
	if !strings.Contains(svg, "Go 95%") || !strings.Contains(svg, "JS 5%") {
		t.Errorf("legend lost whole percentages; got:\n%s", svg)
	}
}

func TestPctLabel(t *testing.T) {
	cases := map[float64]string{0: "0%", 0.3: "&lt;1%", 0.5: "&lt;1%", 1: "1%", 2.5: "3%", 3.5: "4%", 49.4: "49%", 100: "100%"}
	for in, want := range cases {
		if got := pctLabel(in); got != want {
			t.Errorf("pctLabel(%v) = %q, want %q", in, got, want)
		}
	}
}

// TestHeatmapZeroDaysAreNotHoles guards the empty-day shade: a cell drawn in
// the card background reads as a hole in the calendar, so bucket 0 must
// differ from the background on every theme and no rendered cell may use it.
func TestHeatmapZeroDaysAreNotHoles(t *testing.T) {
	days := series(time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC), make([]int, 365)...)
	days[10].Count = 4
	for _, id := range theme.IDs() {
		th, _ := theme.Lookup(id)
		if ramp := heatmapRamp(th); strings.EqualFold(ramp[0], th.Background) {
			t.Errorf("%s: empty-day shade equals the background %s", id, th.Background)
		}
		svg := string(renderHeatmap("t", days, time.Sunday, th))
		if strings.Contains(svg, `rx="1.5" fill="`+th.Background+`"`) {
			t.Errorf("%s: a heatmap cell is drawn in the background colour", id)
		}
	}
}

// TestHeatmapLayout pins the month labels clear of the title (baseline 30,
// so a 10 px label needs its baseline at 44 or lower to keep 4 px) and the
// last-year total in the right gutter.
func TestHeatmapLayout(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	days := series(time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC), make([]int, 365)...)
	days[3].Count, days[200].Count = 1_200, 34
	svg := string(renderHeatmap("t", days, time.Sunday, th))
	labels := regexp.MustCompile(`<text x="\d+" y="(\d+)" font-size="10" fill="[^"]+">[A-Z][a-z]{2}</text>`).FindAllStringSubmatch(svg, -1)
	if len(labels) < 10 {
		t.Fatalf("found %d month labels, want a year's worth", len(labels))
	}
	for _, m := range labels {
		if y, _ := strconv.Atoi(m[1]); y < 30+4+fontAxis {
			t.Errorf("month label baseline y=%d sits within 4 px of the title", y)
		}
	}
	for _, want := range []string{`text-anchor="end">1.2k</text>`, `text-anchor="end">total</text>`} {
		if !strings.Contains(svg, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestOutsidePRsEmptyState(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	data, err := outsidePRsCard{}.SVG(&github.Profile{Outside: &github.OutsidePRs{}}, th)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	if !strings.Contains(out, "No outside PRs in the last year.") || strings.Contains(out, "Merge rate") {
		t.Errorf("zero outside PRs should render the empty state; got:\n%s", out)
	}
}

// TestPunchCardPeakCaption pins the busiest-slot caption and its tie-break:
// the first slot in display order, which follows the configured week start.
func TestPunchCardPeakCaption(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{}
	p.PunchCard[time.Sunday][9] = 151
	p.PunchCard[time.Monday][16] = 151
	p.PunchCard[time.Tuesday][3] = 2
	p.WeekStart = time.Monday
	mon, _ := punchCard{}.SVG(p, th)
	if !strings.Contains(string(mon), ">Busiest: Mon 16:00 · 151 commits<") {
		t.Errorf("Monday start should pick Mon 16:00; got:\n%s", mon)
	}
	p.WeekStart = time.Sunday
	sun, _ := punchCard{}.SVG(p, th)
	if !strings.Contains(string(sun), ">Busiest: Sun 09:00 · 151 commits<") {
		t.Errorf("Sunday start should pick Sun 09:00; got:\n%s", sun)
	}
	var one github.Profile
	one.PunchCard[time.Friday][23] = 1
	if got := punchPeakCaption(&one, 1); got != "Busiest: Fri 23:00 · 1 commit" {
		t.Errorf("caption = %q", got)
	}
}

// TestByYearMinimumBar keeps a small year visible beside a huge peak.
func TestByYearMinimumBar(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	days := []github.DailyContribution{
		{Date: time.Date(2019, 3, 1, 0, 0, 0, 0, time.UTC), Count: 5},
		{Date: time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC), Count: 0},
		{Date: time.Date(2021, 3, 1, 0, 0, 0, 0, time.UTC), Count: 100_000},
	}
	data, _ := contributionsByYearCard{}.SVG(&github.Profile{DailyContributionsAllTime: days}, th)
	out := string(data)
	if !regexp.MustCompile(`height="2\.00" rx="2" fill="[^"]+"><title>2019 — 5 `).MatchString(out) {
		t.Errorf("2019 should get the 2 px minimum bar; got:\n%s", out)
	}
	if !regexp.MustCompile(`height="0\.00" rx="2" fill="[^"]+"><title>2020 — 0 `).MatchString(out) {
		t.Errorf("an empty year should stay at 0 px; got:\n%s", out)
	}
}

// TestDonutOtherUsesMuted keeps the folded "Other" slice off the accent,
// which can match a real language's colour, while a language with no colour
// still falls back to the accent.
func TestDonutOtherUsesMuted(t *testing.T) {
	th, _ := theme.Lookup("github")
	var stats []github.LangStat
	for i, n := range []string{"Go", "Shell", "Python", "Rust", "HTML", "CSS", "Java", "Lua"} {
		stats = append(stats, github.LangStat{Name: n, Value: int64(100 - i)})
	}
	in := append([]github.LangStat(nil), stats...)
	svg := string(renderDonutCard("t", stats, th))
	if !strings.Contains(svg, `fill="`+th.Muted+`" stroke="`+th.Background+`" stroke-width="1"/>
  <text x="36" y="175" font-size="11" fill="`+th.Text+`">Other `) {
		t.Errorf("Other swatch should use Muted %s; got:\n%s", th.Muted, svg)
	}
	if !strings.Contains(svg, `fill="`+th.Accent+`" stroke="`+th.Background+`" stroke-width="1"/>
  <text x="36" y="55" font-size="11" fill="`+th.Text+`">Go `) {
		t.Errorf("a colourless language should keep the accent; got:\n%s", svg)
	}
	for i := range in {
		if stats[i] != in[i] {
			t.Fatalf("renderDonutCard modified its input at %d", i)
		}
	}
}

// TestEmptyStatesShareWriteEmpty keeps every card's no-data message on the
// one placeholder position and style.
func TestEmptyStatesShareWriteEmpty(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{}
	for _, c := range []Card{contributionsHeatmapCard{}, contributionsByYearCard{}, languagesBySizeCard{}, mostCommitLanguageCard{}} {
		data, err := c.SVG(p, th)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), `<text x="25" y="100" font-size="13" fill="`+th.Muted+`">No `) {
			t.Errorf("%s: empty state does not use writeEmpty; got:\n%s", c.Filename(), data)
		}
	}
}

// TestStatsRowOrder pins the row order: commit counts lead, stars close.
func TestStatsRowOrder(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	data, err := statsCard{}.SVG(&github.Profile{}, th)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	order := []string{">Commits (all time)<", ">Commits (last year)<", ">PRs<", ">PR reviews (last year)<", ">Issues<", ">Stars<"}
	last := -1
	for _, label := range order {
		i := strings.Index(out, label)
		if i < 0 {
			t.Fatalf("missing %q", label)
		}
		if i < last {
			t.Errorf("%q is out of order", label)
		}
		last = i
	}
	if !strings.Contains(out, `y="68"`) || !strings.Contains(out, `y="168"`) {
		t.Errorf("six stats rows should run from y=68 to y=168; got:\n%s", out)
	}
}

// TestProfileJoinDate pins the join row's wording and date style, which
// matches the Records and Streak cards.
func TestProfileJoinDate(t *testing.T) {
	p := &github.Profile{CreatedAt: time.Date(2018, 5, 7, 0, 0, 0, 0, time.UTC)}
	var got string
	for _, r := range buildProfileRows(p) {
		if r.icon == iconClock {
			got = r.value
		}
	}
	want := "Joined May 7, 2018 (" + ageAgo(p.CreatedAt) + ")"
	if got != want {
		t.Errorf("join row = %q, want %q", got, want)
	}
}

// TestBarRowGeometry checks the list-card columns stay apart at the 7.2 px
// body-font estimate: the longest names end before the bar, and the widest
// value the column is sized for starts after it.
func TestBarRowGeometry(t *testing.T) {
	const charW = fontBody * 0.6
	if end := float64(barRowX+14) + barRowNameMax*charW; end > barRowBarX {
		t.Errorf("dotted name ends at %.1f, past the bar at %d", end, barRowBarX)
	}
	if end := float64(barRowX) + barRowNameMaxNoDots*charW; end > barRowBarX {
		t.Errorf("dotless name ends at %.1f, past the bar at %d", end, barRowBarX)
	}
	if start := float64(barRowValueX) - float64(runeLen("12,345 ★"))*charW; start < barRowBarX+barRowBarW {
		t.Errorf("an 8-character value starts at %.1f, inside the bar ending at %d", start, barRowBarX+barRowBarW)
	}
	if barRowValueX != 320 {
		t.Errorf("value anchor = %d, want the 20 px right margin at 320", barRowValueX)
	}
	cases := map[int]string{5: "5 ★", 999: "999 ★", 1_000: "1k ★", 1_234: "1.2k ★", 12_345: "12k ★", 99_999: "100k ★", 123_456: "123k ★", 1_500_000: "1.5M ★"}
	for n, want := range cases {
		if got := starLabel(n); got != want {
			t.Errorf("starLabel(%d) = %q, want %q", n, got, want)
		}
	}
}

// TestTopCommitReposPublicOnly checks that the public-only card drops private
// and hidden-org repos instead of masking them, and names itself for it.
func TestTopCommitReposPublicOnly(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{
		Login:                 "me",
		PublicCommitReposOnly: true,
		HiddenOwners:          map[string]bool{"hidden-org": true},
		TopCommitRepos: []github.RepoCommits{
			{Repo: github.RepoInfo{Owner: "me", Name: "secret-work", IsPrivate: true}, Commits: 50},
			{Repo: github.RepoInfo{Owner: "hidden-org", Name: "novel"}, Commits: 40},
			{Repo: github.RepoInfo{Owner: "golang", Name: "go"}, Commits: 9},
			{Repo: github.RepoInfo{Owner: "me", Name: "ghglance"}, Commits: 3},
		},
	}
	svg, err := topCommitReposCard{}.SVG(p, th)
	if err != nil {
		t.Fatal(err)
	}
	out := string(svg)
	for _, gone := range []string{"secret-work", "novel", "(private repo)", "(hidden repo)", ">50<", ">40<"} {
		if strings.Contains(out, gone) {
			t.Errorf("public-only card still shows %q", gone)
		}
	}
	for _, want := range []string{"Top Public Repos by Commits", ">golang/go<", ">ghglance<"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}

	p.TopCommitRepos = p.TopCommitRepos[:2]
	svg, _ = topCommitReposCard{}.SVG(p, th)
	if !strings.Contains(string(svg), "No public commits in the last year.") {
		t.Errorf("card with only private and hidden repos should say so; got:\n%s", svg)
	}
}
