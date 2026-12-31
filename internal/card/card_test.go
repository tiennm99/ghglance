package card

import (
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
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
		"recent-focus.svg",
		"notable-contributions.svg",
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

// TestDonutSingleSlice verifies a 100 % language draws a visible ring at the
// slices' radii: an arc from a point back to itself draws nothing. The ring is
// a stroke with no fill, so nothing is painted behind the hole's text.
func TestDonutSingleSlice(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	stats := []github.LangStat{{Name: "Go", Color: "#00ADD8", Value: 100}}
	svg := string(renderDonutCard("Test", "", stats, donutHole{value: "100", unit: "commits"}, th))

	// 48 +/- 9 spans the inner radius 39 to the outer 57.
	if !strings.Contains(svg, `<circle cx="255" cy="111" r="48.00" fill="none" stroke="#00ADD8" stroke-width="18.00"/>`) {
		t.Errorf("single slice should be a stroked ring; got:\n%s", svg)
	}
	if strings.Contains(svg, "<path") {
		t.Error("single-slice donut still emits an arc")
	}
	for _, want := range []string{
		`<text x="255" y="117" font-size="28" font-weight="700" fill="` + th.Accent + `" text-anchor="middle">100<`,
		`<text x="255" y="131" font-size="10" fill="` + th.Text + `" text-anchor="middle">commits<`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("missing %q in:\n%s", want, svg)
		}
	}
}

// TestDonutNearlyFullSlice covers a language so dominant that the printed ends
// of its arcs would coincide: the outer arc, and with it the ring, or only the
// inner one, which would fill the hole behind the total.
func TestDonutNearlyFullSlice(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	render := func(big, small int64) string {
		return string(renderDonutCard("Test", "", []github.LangStat{
			{Name: "Jupyter Notebook", Color: "#DA5B0B", Value: big},
			{Name: "Shell", Color: "#89e051", Value: small},
		}, donutHole{value: "10", unit: "MB of code"}, th))
	}
	for _, small := range []int64{40, 170} {
		svg := render(10_000_000, small)
		if !strings.Contains(svg, `r="48.00" fill="none" stroke="#DA5B0B" stroke-width="18.00"/>`) || strings.Contains(svg, "<path") {
			t.Errorf("10,000,000 against %d should be one stroked ring; got:\n%s", small, svg)
		}
		for _, want := range []string{">100%<", ">&lt;1%<", ">Shell<"} {
			if !strings.Contains(svg, want) {
				t.Errorf("10,000,000 against %d: missing %q", small, want)
			}
		}
	}
	if got := strings.Count(render(10_000_000, 3_000), "<path"); got != 2 {
		t.Errorf("10,000,000 against 3,000 draws %d arcs, want 2", got)
	}
}

func TestLegendName(t *testing.T) {
	for in, want := range map[string]string{
		"Go":                       "Go",
		"Jupyter Notebook":         "Jupyter Notebook",
		"Common Workflow Language": truncate("Common Workflow Language", 14),
	} {
		if got := legendName(in); got != want {
			t.Errorf("legendName(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestDonutHoleSize pins the size units: decimal, one decimal below 10, and
// no value that rounds to 1000 of a unit.
func TestDonutHoleSize(t *testing.T) {
	cases := []struct {
		bytes       int64
		value, unit string
	}{
		{1, "1", "B of code"},
		{999, "999", "B of code"},
		{1_200, "1.2", "KB of code"},
		{9_949, "9.9", "KB of code"},
		{9_950, "10", "KB of code"},
		{999_499, "999", "KB of code"},
		{999_600, "1.0", "MB of code"},
		{24_000_000, "24", "MB of code"},
		{3_400_000_000, "3.4", "GB of code"},
		{2_000_000_000_000, "2.0", "TB of code"},
	}
	for _, c := range cases {
		got := codeSizeHole([]github.LangStat{{Value: c.bytes - c.bytes/3}, {Value: c.bytes / 3}})
		if got.value != c.value || got.unit != c.unit {
			t.Errorf("%d bytes = %q %q, want %q %q", c.bytes, got.value, got.unit, c.value, c.unit)
		}
	}
	if got := codeSizeHole(nil); got != (donutHole{}) {
		t.Errorf("no languages = %+v, want an empty hole", got)
	}

	th, _ := theme.Lookup("dracula")
	var stats []github.LangStat
	for i := 0; i < 12; i++ { // more than the legend shows: the tail still counts
		stats = append(stats, github.LangStat{Name: "L" + strconv.Itoa(i), Value: 2_000_000})
	}
	data, err := languagesBySizeCard{}.SVG(&github.Profile{LanguagesBySize: stats}, th)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{">24<", ">MB of code<", ">no forks<"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q", want)
		}
	}
}

// TestDonutEmpty verifies the zero-stats fallback path.
func TestDonutEmpty(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	svg := string(renderDonutCard("Test", "", nil, donutHole{}, th))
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
	svg := string(renderDonutCard("Test", "", stats, donutHole{}, th))
	for _, want := range []string{"Go", "TypeScript", "Python", "Rust", "JavaScript", "HTML", "Other"} {
		if !strings.Contains(svg, ">"+want+"<") {
			t.Errorf("expected legend row for %q; not found in:\n%s", want, svg)
		}
	}
	// Shell, Kotlin, Java are outside the top 6 and roll into Other.
	for _, dropped := range []string{">Shell<", ">Kotlin<", ">Java<"} {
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

// TestOnlyFourFontSizes holds every card to the shared type scale: title,
// content, note and headline number, nothing else.
func TestOnlyFourFontSizes(t *testing.T) {
	allowed := map[string]bool{
		strconv.Itoa(fontTitle): true, strconv.Itoa(fontBody): true,
		strconv.Itoa(fontNote): true, strconv.Itoa(fontHero): true,
	}
	re := regexp.MustCompile(`font-size="([^"]+)"`)
	th, _ := theme.Lookup("dracula")
	for _, p := range []*github.Profile{adversarialProfile(), {}} {
		for _, c := range allCards {
			svg, err := c.SVG(p, th)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range re.FindAllStringSubmatch(string(svg), -1) {
				if !allowed[m[1]] {
					t.Errorf("%s: font-size %s is outside the type scale", c.Filename(), m[1])
				}
			}
		}
	}
}

// TestHeaderTruncatesBesideNote keeps a long title clear of its note at the
// fixed title size.
func TestHeaderTruncatesBesideNote(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	note := "@" + strings.Repeat("n", 39)
	out := header(th, strings.Repeat("x", 200), note)
	m := regexp.MustCompile(`font-weight="600" fill="[^"]+">([^<]+)<`).FindStringSubmatch(out)
	if m == nil {
		t.Fatal("no title")
	}
	titleEnd := cardInset + textWidth(m[1], fontTitle)
	noteStart := float64(cardW-cardInset) - textWidth(note, fontNote)
	if titleEnd > noteStart {
		t.Errorf("title ends at %.0f, past the note at %.0f", titleEnd, noteStart)
	}
}

func TestEscapeXML(t *testing.T) {
	got := escapeXML(`<a & "b" 'c'>`)
	want := "&lt;a &amp; &quot;b&quot; &apos;c&apos;&gt;"
	if got != want {
		t.Errorf("escapeXML=%q want %q", got, want)
	}
}

// tinyProfile is a brand-new account: one repo and two contributions, on the
// first two days of the current month.
func tinyProfile() *github.Profile {
	now := time.Now().UTC()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	days := series(first, 1, 1)
	repo := github.RepoInfo{Owner: "new", Name: "hello", Stars: 1, PrimaryLanguage: "Go", PrimaryColor: "#00ADD8"}
	p := &github.Profile{
		Login: "new", CreatedAt: first, RepoCount: 1, TotalStars: 1,
		TotalCommits: 2, TotalCommitsAllTime: 2,
		DailyContributions: days, DailyContributionsAllTime: days,
		TopRepos:            []github.RepoInfo{repo},
		TopCommitRepos:      []github.RepoCommits{{Repo: repo, Commits: 2}},
		LanguagesBySize:     []github.LangStat{{Name: "Go", Color: "#00ADD8", Value: 420}},
		CommitsByLanguage:   []github.LangStat{{Name: "Go", Color: "#00ADD8", Value: 2}},
		CommitsWithLanguage: 2,
		RecentRepos:         []github.RecentRepo{{Repo: repo, Weeks: [12]int{11: 2}, Total: 2}},
		Outside: &github.OutsidePRs{Merged: 1, MergedRepoCount: 1,
			TopRepos: []github.OutsideRepo{{NameWithOwner: "golang/go", Merged: 1, Stars: 120_000, PrimaryColor: "#00ADD8"}}},
	}
	p.PunchCard[time.Monday][9] = 1
	p.PunchCard[time.Tuesday][9] = 1
	return p
}

// TestCardsFitFrame renders every card for an empty, a tiny and an
// adversarial profile and asserts everything stays inside the 340×200 frame.
// This is the automated half of the "fit-the-frame invariant" from
// docs/design-guidelines.md — a guard against future card changes that would
// silently overflow only for non-author profiles.
func TestCardsFitFrame(t *testing.T) {
	profiles := []struct {
		name string
		p    *github.Profile
	}{
		{"empty", &github.Profile{}},
		{"tiny", tinyProfile()},
		{"adversarial", adversarialProfile()},
		{"wide characters", wideProfile()},
	}
	for _, id := range []string{"dracula", "alucard"} {
		th, ok := theme.Lookup(id)
		if !ok {
			t.Fatalf("%s theme missing", id)
		}
		for _, pr := range profiles {
			for _, c := range allCards {
				data, err := c.SVG(pr.p, th)
				if err != nil {
					t.Fatal(err)
				}
				assertInFrame(t, id+"/"+pr.name+"/"+c.Filename(), string(data))
			}
		}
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

	if strings.Contains(svg, "NaN") || strings.Contains(svg, "Inf") {
		t.Errorf("%s: a coordinate is not a number", name)
	}

	for _, r := range parseRects(svg) {
		if r.w < 0 || r.h < 0 || r.x < 0 || r.y < 0 || r.x+r.w > maxX || r.y+r.h > maxY {
			t.Errorf("%s: <rect> %+v outside frame", name, r)
		}
	}

	// <text> elements: the x attribute is the anchor point, but the string
	// actually extends outward from it. Right-anchored axis labels are the
	// classic overflow trap — the attr x stays inside the frame while the
	// rendered digits spill past x=0. Estimate width conservatively
	// (0.6 × font-size per Latin char, where Segoe UI averages ~0.55, and 1 ×
	// for CJK and emoji).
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

		width := textWidth(html.UnescapeString(text), 1) * fontSize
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

type svgRect struct {
	x, y, w, h float64
	fill       string
}

var rectTag = regexp.MustCompile(`<rect ([^>]*)>`)
var rectAttr = regexp.MustCompile(`(?:^| )(x|y|width|height|fill)="([^"]*)"`)

// parseRects returns every <rect> of svg in document order, the card frame
// first.
func parseRects(svg string) []svgRect {
	var out []svgRect
	for _, m := range rectTag.FindAllStringSubmatch(svg, -1) {
		var r svgRect
		for _, a := range rectAttr.FindAllStringSubmatch(m[1], -1) {
			v, _ := strconv.ParseFloat(a[2], 64)
			switch a[1] {
			case "x":
				r.x = v
			case "y":
				r.y = v
			case "width":
				r.w = v
			case "height":
				r.h = v
			case "fill":
				r.fill = a[2]
			}
		}
		out = append(out, r)
	}
	return out
}

func runeLen(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}

// wideProfile has the free-text fields in CJK, whose characters are almost
// twice as wide as Latin ones.
func wideProfile() *github.Profile {
	p := tinyProfile()
	p.Login = "yamada-taro-dev"
	p.Name = strings.Repeat("山田太郎", 8)
	p.Company = strings.Repeat("株式会社", 10)
	p.Location = "東京 🗼 " + strings.Repeat("日本", 20)
	return p
}

// TestWideTitleClearsNote keeps a CJK display name off the login beside it.
func TestWideTitleClearsNote(t *testing.T) {
	p := wideProfile()
	out := renderCard(t, profileCard{}, p)
	title := textBlock.FindStringSubmatch(out)[2]
	if !strings.HasSuffix(title, "…") {
		t.Errorf("title %q is not truncated", title)
	}
	titleEnd := cardInset + textWidth(title, fontTitle)
	noteStart := cardW - cardInset - textWidth("@"+p.Login, fontNote)
	if titleEnd > noteStart {
		t.Errorf("title ends at %.1f, past the note's start at %.1f", titleEnd, noteStart)
	}
}

// TestWideCharactersCountOneEm pins the estimate itself, which the layout
// tests above measure with.
func TestWideCharactersCountOneEm(t *testing.T) {
	for _, s := range []string{"山田", "한국", "🗼🎉", "⭐✨"} {
		if got := textWidth(s, 10); got != 20 {
			t.Errorf("textWidth(%q, 10) = %v, want 20", s, got)
		}
	}
	// 23 wide characters take 276 of the 288 px and the ellipsis 7.2.
	if got, want := truncateWidth(strings.Repeat("山", 30), 288, 12), strings.Repeat("山", 23)+"…"; got != want {
		t.Errorf("truncateWidth = %q, want %q", got, want)
	}
}

// TestTruncateWidthMatchesTruncateOnLatin keeps Latin text cut where the
// character limits put it.
func TestTruncateWidthMatchesTruncateOnLatin(t *testing.T) {
	for n := 1; n <= 60; n++ {
		s := strings.Repeat("x", n)
		if got, want := truncateWidth(s, rowMaxText*fontBody*charWidth, fontBody), truncate(s, rowMaxText); got != want {
			t.Errorf("%d characters: truncateWidth = %q, truncate = %q", n, got, want)
		}
	}
}

// TestRepoWithoutLanguageGetsRing covers both lists that print language dots.
func TestRepoWithoutLanguageGetsRing(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	ring := func(cx int) string {
		return fmt.Sprintf(`<circle cx="%d" cy="51" r="3.25" fill="none" stroke="%s" stroke-width="1.5"/>`, cx, th.Muted)
	}
	var b strings.Builder
	writeBarRows(&b, []barRow{{name: "docs", value: 1, label: "1"}}, 55, true, th)
	if !strings.Contains(b.String(), ring(barRowDotX)) {
		t.Errorf("bar row: no ring in\n%s", b.String())
	}
	r := recentRepo("me", "docs", 1)
	r.Repo.PrimaryColor = ""
	if out := renderCard(t, recentFocusCard{}, &github.Profile{Login: "me", RecentRepos: []github.RecentRepo{r}}); !strings.Contains(out, ring(24)) {
		t.Errorf("recent focus: no ring in\n%s", out)
	}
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
		TotalPRsLastYear:    999_999,
		TotalIssuesLastYear: 99_999,
		TotalReviewsAllTime: 9_999_999,
		CommitsWithLanguage: 9_999_999,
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
		recent := github.RecentRepo{Repo: rc.Repo, Capped: true}
		for w := range recent.Weeks {
			recent.Weeks[w] = 99_999 * (w % 3)
			recent.Total += recent.Weeks[w]
		}
		p.RecentRepos = append(p.RecentRepos, recent)
	}
	for d := 0; d < 7; d++ {
		for h := 0; h < 24; h++ {
			p.PunchCard[d][h] = 999_999 - d*h
		}
	}
	p.TotalPRs = 999_999_999
	p.Outside = &github.OutsidePRs{Merged: 999_999_999, Closed: 999_999_999, Open: 999_999_999, MergedRepoCount: 999_999}
	for i := 0; i < 8; i++ {
		p.Outside.TopRepos = append(p.Outside.TopRepos, github.OutsideRepo{NameWithOwner: "some-very-long-organization-name/" + long, Merged: 999_999 - i, Stars: 999_999 - i, PrimaryColor: "#00ADD8"})
	}
	return p
}

// TestHeatmapRampDistinctForEveryTheme guards the heatmap against palettes
// whose colors mixHex cannot parse, which collapse all five intensity levels
// into a single color.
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

func TestMixHex(t *testing.T) {
	for _, c := range []struct {
		ratio float64
		want  string
	}{{0, "#282a36"}, {0.5, "#725e97"}, {1, "#bd93f9"}} {
		if got := mixHex("#282a36", "#bd93f9", c.ratio); got != c.want {
			t.Errorf("ratio %v: %s, want %s", c.ratio, got, c.want)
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
	cases := []struct {
		name   string
		counts []int
		want   []int
	}{
		{"every day alike", []int{1, 1, 0, 1}, []int{4, 4, 0, 4}},
		{"two tied at the top", []int{1, 2, 9, 9}, []int{1, 2, 4, 4}},
		{"most tied at the top", []int{1, 2, 2, 2, 2}, []int{1, 4, 4, 4, 4}},
		{"tied below the top", []int{1, 1, 1, 1, 9}, []int{1, 1, 1, 1, 4}},
	}
	for _, c := range cases {
		limits := quartileLimitsInts(c.counts)
		for i, n := range c.counts {
			if got := bucketFor(n, limits); got != c.want[i] {
				t.Errorf("%s: count %d lands in bucket %d, want %d (limits %v)", c.name, n, got, c.want[i], limits)
			}
		}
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

// TestByYearLabelStride keeps labelled rows readable at every realistic
// history length (GitHub launched in 2008), the last year always among them.
func TestByYearLabelStride(t *testing.T) {
	for _, n := range []int{1, 8, 11, 12, 20, 30, 39, 40, 57, 58} {
		h := byYearRowPitch(n)
		prev, labelled := -1, 0
		for r, on := range byYearLabels(n, n-1, h) {
			if !on {
				continue
			}
			if gap := float64(r-prev) * h; prev >= 0 && gap < 10 {
				t.Errorf("n=%d: labels of rows %d and %d sit %.1f px apart", n, prev, r, gap)
			}
			prev = r
			labelled++
		}
		if prev != n-1 {
			t.Errorf("n=%d: last labelled row is %d, want the last year", n, prev)
		}
		if n <= 11 && labelled != n {
			t.Errorf("n=%d: %d rows labelled, want every year up to 11", n, labelled)
		}
	}
}

// TestByYearLabelsPeakYear prints the highlighted year on histories too long
// to print every one, without touching its neighbours or losing the last year.
func TestByYearLabelsPeakYear(t *testing.T) {
	for n := 1; n <= 60; n++ {
		h := byYearRowPitch(n)
		for peak := 0; peak < n; peak++ {
			labels := byYearLabels(n, peak, h)
			if !labels[n-1] {
				t.Errorf("n=%d, peak %d: the last year lost its label", n, peak)
			}
			if touchesLast := float64(n-1-peak)*h < 10; !labels[peak] && !touchesLast {
				t.Errorf("n=%d: peak row %d has no label", n, peak)
			}
			prev := -1
			for r, on := range labels {
				if !on {
					continue
				}
				if prev >= 0 && float64(r-prev)*h < 10 {
					t.Errorf("n=%d, peak %d: labels of rows %d and %d touch", n, peak, prev, r)
				}
				prev = r
			}
		}
	}

	var days []github.DailyContribution
	for y := 2009; y <= 2026; y++ {
		n := 10
		if y == 2023 {
			n = 4_307
		}
		days = append(days, dayAt(y, 3, 1, n))
	}
	out := renderCard(t, contributionsByYearCard{}, &github.Profile{DailyContributionsAllTime: days})
	for want, on := range map[string]bool{">2023<": true, ">4.3k<": true, ">2026<": true, ">2020<": true, ">2022<": false, ">2024<": false} {
		if strings.Contains(out, want) != on {
			t.Errorf("label %s printed = %v, want %v", want, !on, on)
		}
	}
}

// TestByYearGridCells ties every month cell to the row of its own year's
// label and to the shade of its total, and only the peak year's bar to the
// full accent.
func TestByYearGridCells(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	out := renderCard(t, contributionsByYearCard{}, &github.Profile{DailyContributionsAllTime: []github.DailyContribution{
		dayAt(2024, 2, 1, 1), dayAt(2025, 6, 1, 90), dayAt(2025, 11, 1, 20), dayAt(2026, 1, 1, 5),
	}})
	labelY := map[string]float64{}
	for _, m := range regexp.MustCompile(`<text x="20" y="([\d.]+)" [^>]*>(\d{4})<`).FindAllStringSubmatch(out, -1) {
		labelY[m[2]], _ = strconv.ParseFloat(m[1], 64)
	}
	if len(labelY) != 3 {
		t.Fatalf("year labels = %v, want 2024 to 2026", labelY)
	}
	want := map[string]struct {
		x    float64
		fill string
	}{
		"2024-02 — 1":  {67, mixHex(th.Background, th.Accent, 0.25)},
		"2026-01 — 5":  {53, mixHex(th.Background, th.Accent, 0.50)},
		"2025-11 — 20": {193, mixHex(th.Background, th.Accent, 0.75)},
		"2025-06 — 90": {123, th.Accent},
	}
	cells := regexp.MustCompile(`(<rect [^>]*>)<title>(\d{4})(-[^<]*)<`).FindAllStringSubmatch(out, -1)
	if len(cells) != len(want) {
		t.Fatalf("%d cells, want %d", len(cells), len(want))
	}
	for _, m := range cells {
		r, w := parseRects(m[1])[0], want[m[2]+m[3]]
		if r.x != w.x || r.fill != w.fill {
			t.Errorf("cell %s%s at x=%v in %s, want x=%v in %s", m[2], m[3], r.x, r.fill, w.x, w.fill)
		}
		// A label's baseline is 3.5 px below the middle of its row.
		if mid := r.y + r.h/2; math.Abs(mid+3.5-labelY[m[2]]) > 0.02 {
			t.Errorf("cell %s%s is centred on y=%.2f, its year's label sits at %.2f", m[2], m[3], mid, labelY[m[2]])
		}
	}
	dim := mixHex(th.Background, th.Accent, 0.55)
	for year, fill := range map[string]string{"2024": dim, "2025": th.Highlight, "2026": dim} {
		_, group, _ := strings.Cut(out, "<title>"+year+" — ")
		group, _, _ = strings.Cut(group, "</g>")
		if bars := parseRects(group); len(bars) != 2 || bars[1].fill != fill {
			t.Errorf("%s: track and bar = %+v, want the bar in %s", year, bars, fill)
		}
	}
}

// TestTopStarredReposPublicOnly keeps private repo names off the card, which
// usually lands on a public profile.
func TestTopStarredReposPublicOnly(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{TopRepos: []github.RepoInfo{
		{Owner: "u", Name: "public-one", Stars: 9},
		{Owner: "u", Name: "secret-one", Stars: 5, IsPrivate: true},
	}}
	data, err := topStarredReposCard{}.SVG(p, th)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), ">public-one<") || strings.Contains(string(data), "secret-one") {
		t.Errorf("want the public repo only; got:\n%s", data)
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
	for _, want := range []string{"golang/go", ">ghglance<"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// TestListCardsMaskHiddenOrgRepos checks that no card names a repo of an org
// the user belongs to without showing it: the top lists drop it, the
// outside-PRs list prints "(hidden repo)", and public orgs and upstream owners
// stay.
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
		{topCommitReposCard{}, []string{">public-org/site<", ">ghglance<", ">20<"}},
		{topStarredReposCard{}, []string{">site<", ">ghglance<", ">5 ★<"}},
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

// TestOutsidePRsLayout pins the headline numbers, the absence of the open
// count and the dotless repo list: every dot there would share one
// color, so the list draws none while the language-colored lists keep theirs.
func TestOutsidePRsLayout(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{Outside: &github.OutsidePRs{
		Merged: 26, Closed: 8, Open: 33, MergedRepoCount: 11,
		TopRepos: []github.OutsideRepo{
			{NameWithOwner: "datafaker-net/datafaker", Merged: 12, Stars: 31},
			{NameWithOwner: "golang/go", Merged: 8, Stars: 977},
			{NameWithOwner: "a/third", Merged: 4, Stars: 55},
			{NameWithOwner: "a/fourth", Merged: 2, Stars: 666},
		},
	}}
	data, err := outsidePRsCard{}.SVG(p, th)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	for _, want := range []string{">Merged<", ">Merge rate<", ">76%<", ">Repos<", ">11<",
		`y="110" font-size="10" fill="` + th.Text + `" text-anchor="middle">26 of 34<`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	// The first three repos, each with its merged count and not its stars.
	for y, row := range map[int][2]string{132: {"datafaker-net/datafaker", "12"}, 152: {"golang/go", "8"}, 172: {"a/third", "4"}} {
		at := `y="` + strconv.Itoa(y) + `" font-size="12" `
		for _, want := range []string{
			`<text x="26" ` + at + `fill="` + th.Text + `">` + row[0] + "<",
			`<text x="320" ` + at + `font-weight="600" fill="` + th.Text + `" text-anchor="end">` + row[1] + "<",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q", want)
			}
		}
	}
	if strings.Contains(out, "a/fourth") {
		t.Error("a fourth repo does not fit under the headline numbers")
	}
	if strings.Contains(out, "opened") || strings.Contains(out, "Open now") || strings.Contains(out, "<circle") {
		t.Errorf("open count must leave the headline and the list must have no dots; got:\n%s", out)
	}

	if strings.Contains(out, "in newest") {
		t.Error("a complete list must not say it was capped")
	}

	starred, err := topStarredReposCard{}.SVG(&github.Profile{TopRepos: []github.RepoInfo{{Owner: "u", Name: "r", Stars: 3, PrimaryColor: "#00ADD8"}}}, th)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(starred), `<circle cx="29" cy="51" r="4" fill="#00ADD8"/>`) {
		t.Errorf("top-starred rows should keep their language dot; got:\n%s", starred)
	}
}

// TestOutsidePRsCappedListDetail checks that a repo count read from part of
// the merged PRs says how many it covers, and that nothing decided means no
// ratio.
func TestOutsidePRsCappedListDetail(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{Outside: &github.OutsidePRs{
		Merged: 1_500, MergedRepoCount: 2,
		TopRepos: []github.OutsideRepo{{NameWithOwner: "a/b", Merged: 600}, {NameWithOwner: "c/d", Merged: 400}},
	}}
	data, err := outsidePRsCard{}.SVG(p, th)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{">in newest 1k<", ">1.5k of 1.5k<"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in:\n%s", want, data)
		}
	}

	data, err = outsidePRsCard{}.SVG(&github.Profile{Outside: &github.OutsidePRs{Open: 3}}, th)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), " of ") || strings.Contains(string(data), "in newest") {
		t.Errorf("only open PRs should print no details; got:\n%s", data)
	}
}

func TestDonutLegendTinyShare(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	stats := []github.LangStat{{Name: "Go", Value: 95_000}, {Name: "JS", Value: 4_700}, {Name: "Shell", Value: 300}}
	svg := string(renderDonutCard("t", "", stats, donutHole{}, th))
	if !strings.Contains(svg, ">&lt;1%<") {
		t.Errorf("legend should show a sub-1%% share as <1%%; got:\n%s", svg)
	}
	if strings.Contains(svg, ">0%<") {
		t.Errorf("legend shows a visible slice as 0%%")
	}
	if !strings.Contains(svg, ">95%<") || !strings.Contains(svg, ">5%<") {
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
		if y, _ := strconv.Atoi(m[1]); y < 30+4+fontNote {
			t.Errorf("month label baseline y=%d sits within 4 px of the title", y)
		}
	}
	for _, want := range []string{`text-anchor="end">1,234 · last year</text>`} {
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
	if !strings.Contains(string(mon), ">Busiest: Mon 16:00 · 151 of 304 commits<") {
		t.Errorf("Monday start should pick Mon 16:00; got:\n%s", mon)
	}
	p.WeekStart = time.Sunday
	sun, _ := punchCard{}.SVG(p, th)
	if !strings.Contains(string(sun), ">Busiest: Sun 09:00 · 151 of 304 commits<") {
		t.Errorf("Sunday start should pick Sun 09:00; got:\n%s", sun)
	}
	var one github.Profile
	one.PunchCard[time.Friday][23] = 1
	if got := punchPeakCaption(&one, 1, 1); got != "Busiest: Fri 23:00 · 1 of 1 commit" {
		t.Errorf("caption = %q", got)
	}
}

// TestPunchCardShading checks that dots are shaded by quartile, from a floor
// that stays readable, and that the busiest slots, ties included, get the
// highlight.
func TestPunchCardShading(t *testing.T) {
	th, _ := theme.Lookup("alucard")
	fills := func(counts ...int) map[string]string {
		p := &github.Profile{}
		copy(p.PunchCard[time.Monday][:], counts)
		data, err := punchCard{}.SVG(p, th)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, m := range regexp.MustCompile(`fill="([^"]+)"><title>[^<]* — (\d+)<`).FindAllStringSubmatch(string(data), -1) {
			out[m[2]] = m[1]
		}
		return out
	}
	got := fills(1, 5, 20, 90)
	want := map[string]string{
		"1":  mixHex(th.Background, th.Accent, 0.40),
		"5":  mixHex(th.Background, th.Accent, 0.60),
		"20": mixHex(th.Background, th.Accent, 0.80),
		"90": th.Highlight,
	}
	seen := map[string]bool{}
	for n, fill := range want {
		if got[n] != fill {
			t.Errorf("count %s drawn in %q, want %q", n, got[n], fill)
		}
		seen[fill] = true
	}
	if len(seen) != 4 {
		t.Errorf("shades are not distinct: %v", want)
	}
	if got := fills(1, 2, 7, 7, 7); got["7"] != th.Highlight {
		t.Errorf("tied busiest slots drawn in %q, want the highlight %q", got["7"], th.Highlight)
	}
}

// TestByYearGridMinimumBar keeps a small year visible beside a huge peak and
// draws no bar for an empty one.
func TestByYearGridMinimumBar(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	days := []github.DailyContribution{
		dayAt(2019, 3, 1, 1), dayAt(2020, 3, 1, 0), dayAt(2021, 3, 1, 13_000),
	}
	data, err := contributionsByYearCard{}.SVG(&github.Profile{DailyContributionsAllTime: days}, th)
	if err != nil {
		t.Fatal(err)
	}
	var widths []float64
	for _, r := range parseRects(string(data)) {
		if r.x == 228 {
			widths = append(widths, r.w)
		}
	}
	// Each year's track, then its bar when it has one.
	if want := []float64{54, 2, 54, 54, 54}; !slices.Equal(widths, want) {
		t.Errorf("track and bar widths = %v, want %v", widths, want)
	}
	for _, want := range []string{`text-anchor="end">1<`, `text-anchor="end">0<`, `font-weight="600" fill="` + th.Text + `" text-anchor="end">13k<`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in:\n%s", want, data)
		}
	}
}

// TestByYearNoFutureMonths draws only the months the series holds, each in
// its calendar column.
func TestByYearNoFutureMonths(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	days := series(start, make([]int, 365+31+28+10)...) // to 10 March 2026
	days[400].Count = 3
	data, err := contributionsByYearCard{}.SVG(&github.Profile{DailyContributionsAllTime: days}, th)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	if n := len(regexp.MustCompile(`<title>\d{4}-\d{2} — `).FindAllString(out, -1)); n != 15 {
		t.Errorf("%d month cells, want 12 + 3", n)
	}
	if strings.Contains(out, "2026-04") {
		t.Error("a month after the series' end got a cell")
	}
	if !regexp.MustCompile(`<rect x="81" [^>]*><title>2026-03 — 0<`).MatchString(out) {
		t.Errorf("March should sit in the third column at x=81; got:\n%s", out)
	}
}

// TestByYearTotalsUnchanged ties the printed totals to the year sums.
func TestByYearTotalsUnchanged(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	counts := make([]int, 365*6)
	for i := range counts {
		counts[i] = i % 23
	}
	days := series(time.Date(2020, 5, 1, 0, 0, 0, 0, time.UTC), counts...)
	data, err := contributionsByYearCard{}.SVG(&github.Profile{DailyContributionsAllTime: days}, th)
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, m := range regexp.MustCompile(`text-anchor="end">([^<]+)<`).FindAllStringSubmatch(string(data), -1)[1:] { // [0] is the title note
		got = append(got, m[1])
	}
	for _, b := range aggregateByYear(days) {
		want = append(want, compactInt(b.Count))
	}
	if !slices.Equal(got, want) {
		t.Errorf("printed totals = %v, want %v", got, want)
	}
}

// TestDonutOtherUsesMuted keeps the folded "Other" slice off the accent,
// which can match a real language's colour, while a language with no colour
// still falls back to the accent.
func TestDonutOtherUsesMuted(t *testing.T) {
	th, _ := theme.Lookup("alucard")
	var stats []github.LangStat
	for i, n := range []string{"Go", "Shell", "Python", "Rust", "HTML", "CSS", "Java", "Lua"} {
		stats = append(stats, github.LangStat{Name: n, Value: int64(100 - i)})
	}
	in := append([]github.LangStat(nil), stats...)
	svg := string(renderDonutCard("t", "", stats, donutHole{}, th))
	if !strings.Contains(svg, `<circle cx="24" cy="171" r="4" fill="`+th.Muted+`"/>
  <text x="34" y="175" font-size="12" fill="`+th.Text+`">Other<`) {
		t.Errorf("Other swatch should use Muted %s; got:\n%s", th.Muted, svg)
	}
	if !strings.Contains(svg, `<circle cx="24" cy="51" r="4" fill="`+th.Accent+`"/>
  <text x="34" y="55" font-size="12" fill="`+th.Text+`">Go<`) {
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
		if !strings.Contains(string(data), `<text x="170" y="119" font-size="12" fill="`+th.Muted+`" text-anchor="middle">No `) {
			t.Errorf("%s: empty state does not use writeEmpty; got:\n%s", c.Filename(), data)
		}
	}
}

// TestProfileJoinDate pins the join row's wording and date style, which
// matches the Records and Streak cards.
func TestProfileJoinDate(t *testing.T) {
	rows := buildProfileRows(&github.Profile{CreatedAt: time.Date(2018, 5, 7, 0, 0, 0, 0, time.UTC)})
	if len(rows) != 1 || rows[0].icon != iconClock || rows[0].label != "Joined May 7, 2018" {
		t.Errorf("rows = %+v, want the join date alone", rows)
	}
	if rows := buildProfileRows(&github.Profile{}); len(rows) != 0 {
		t.Errorf("no creation date should give no join row; got %+v", rows)
	}
}

// TestProfileHeroes pins the column order, the age units with their plurals
// and the exact figure under a compacted number.
func TestProfileHeroes(t *testing.T) {
	now := time.Now()
	// Mid-month arithmetic would drift when today is the 29th to 31st, so
	// month offsets start from the first of the month.
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	cases := []struct {
		created      time.Time
		value, label string
	}{
		{first.AddDate(-8, 0, 0), "8", "Years"},
		{first.AddDate(-1, 0, 0), "1", "Year"},
		{first.AddDate(0, -3, 0), "3", "Months"},
		{first.AddDate(0, -1, 0), "1", "Month"},
		{now.Add(-5*24*time.Hour - time.Hour), "5", "Days"},
		{now.Add(-25 * time.Hour), "1", "Day"},
		{now.Add(-time.Hour), "0", "Days"},
	}
	for _, c := range cases {
		cols := buildProfileHeroes(&github.Profile{CreatedAt: c.created, RepoCount: 42, Followers: 1_234_567})
		want := []hero{{c.value, c.label, ""}, {"42", "Repos", ""}, {"1.2M", "Followers", "1,234,567"}}
		if !slices.Equal(cols, want) {
			t.Errorf("created %s: heroes = %+v, want %+v", c.created.Format(time.DateOnly), cols, want)
		}
	}
	cols := buildProfileHeroes(&github.Profile{RepoCount: 1, Followers: 99_999})
	if want := []hero{{"1", "Repo", ""}, {"99,999", "Followers", ""}}; !slices.Equal(cols, want) {
		t.Errorf("no creation date: heroes = %+v, want %+v", cols, want)
	}
	cols = buildProfileHeroes(&github.Profile{RepoCount: 0, Followers: 1})
	if want := []hero{{"0", "Repos", ""}, {"1", "Follower", ""}}; !slices.Equal(cols, want) {
		t.Errorf("one follower: heroes = %+v, want %+v", cols, want)
	}
}

// TestProfileRowsCentred keeps one to four icon rows centred under the
// headline numbers.
func TestProfileRowsCentred(t *testing.T) {
	for _, c := range []struct {
		n         int
		hasDetail bool
		want      int
	}{{1, false, 154}, {2, false, 144}, {3, false, 134}, {4, false, 124}, {3, true, 134}, {4, true, 130}} {
		if got := profileRowsY0(c.n, c.hasDetail); got != c.want {
			t.Errorf("%d rows (detail above: %v) start at y=%d, want %d", c.n, c.hasDetail, got, c.want)
		}
	}
	if full := renderCard(t, profileCard{}, adversarialProfile()); !strings.Contains(full, `<text x="40" y="130" `) || !strings.Contains(full, `<text x="40" y="190" `) {
		t.Errorf("four rows under an exact figure should span y=130 to 190; got:\n%s", full)
	}
	th, _ := theme.Lookup("dracula")
	data, err := profileCard{}.SVG(&github.Profile{Login: "u", Company: "c", Location: "l", CreatedAt: time.Date(2018, 5, 7, 0, 0, 0, 0, time.UTC)}, th)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<text x="40" y="134" `, `<text x="40" y="154" `, `<text x="40" y="174" `} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in:\n%s", want, data)
		}
	}
}

// TestBarRowGeometry checks the list-card columns stay apart at the 7.2 px
// body-font estimate: the longest names stay on the bar's track, and the
// widest value the column is sized for starts after it.
func TestBarRowGeometry(t *testing.T) {
	const charW = fontBody * 0.6
	const barEnd = barRowBarX + barRowBarW
	near := func(got, want float64) bool { return math.Abs(got-want) < 0.01 }
	if end := barRowNameX + barRowNameMax*charW; !near(end, 255) {
		t.Errorf("a 30-character dotted name ends at %.1f, want 255", end)
	}
	if end := barRowNameXNoDots + barRowNameMaxNoDots*charW; !near(end, 256.4) {
		t.Errorf("a 32-character dotless name ends at %.1f, want 256.4", end)
	}
	if start := barRowValueX - float64(runeLen("12,345 ★"))*charW; !near(start, 262.4) || start < barEnd {
		t.Errorf("an 8-character value starts at %.1f, want 262.4, past the bar's end at %d", start, barEnd)
	}

	th, _ := theme.Lookup("dracula")
	var b strings.Builder
	writeBarRows(&b, []barRow{{name: "big", value: 1_000_000, label: "1M"}, {name: "half", value: 500_000, label: "500k"}, {name: "small", value: 1, label: "1"}}, 55, true, th)
	tint := mixHex(th.Background, th.Accent, 0.22)
	// The shortest bar beside a dot ends past it, at x=37.
	want := []svgRect{{20, 42, 240, 17, tint}, {20, 62, 120, 17, tint}, {20, 82, 17, 17, tint}}
	if got := parseRects(b.String()); !slices.Equal(got, want) {
		t.Errorf("bars = %+v, want %+v", got, want)
	}
	b.Reset()
	writeBarRows(&b, []barRow{{name: "big", value: 1_000_000, label: "1M"}, {name: "small", value: 1, label: "1"}}, 55, false, th)
	if got := parseRects(b.String()); len(got) != 2 || got[1].w != 4 {
		t.Errorf("dotless bars = %+v, want a 4 px minimum", got)
	}

	cases := map[int]string{5: "5 ★", 999: "999 ★", 1_000: "1k ★", 1_234: "1.2k ★", 12_345: "12k ★", 99_999: "100k ★", 123_456: "123k ★", 1_500_000: "1.5M ★"}
	for n, want := range cases {
		if got := starLabel(n); got != want {
			t.Errorf("starLabel(%d) = %q, want %q", n, got, want)
		}
	}
}

// TestPalettesAreReadable holds every theme to WCAG: 4.5:1 for words and
// numbers, on the tinted bars too, and 3:1 for marks and axis labels.
func TestPalettesAreReadable(t *testing.T) {
	for _, id := range theme.IDs() {
		th, _ := theme.Lookup(id)
		for _, c := range []struct {
			what, fg, bg string
			want         float64
		}{
			{"text", th.Text, th.Background, 4.5},
			{"text on a bar", th.Text, barRowTint(th), 4.5},
			{"title", th.Title, th.Background, 4.5},
			{"accent", th.Accent, th.Background, 4.5},
			{"highlight", th.Highlight, th.Background, 3},
			{"muted", th.Muted, th.Background, 3},
			{"bar", barRowTint(th), th.Background, 1.1},
		} {
			if got := contrast(c.fg, c.bg); got < c.want {
				t.Errorf("%s: %s %s on %s is %.2f:1, want %v", id, c.what, c.fg, c.bg, got, c.want)
			}
		}
	}
	if got := contrast("#ffffff", "#000000"); math.Abs(got-21) > 0.01 {
		t.Errorf("white on black = %.2f, want 21", got)
	}
}

// contrast is the WCAG contrast ratio of two colors.
func contrast(a, b string) float64 {
	lum := func(c string) float64 {
		lin := func(channel int) float64 {
			v := float64(channel) / 255
			if v <= 0.04045 {
				return v / 12.92
			}
			return math.Pow((v+0.055)/1.055, 2.4)
		}
		r, g, b := parseHex(c)
		return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
	}
	la, lb := lum(a), lum(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// TestTopCommitReposPublicOnly checks that the public-only card drops private
// and hidden-org repos instead of masking them, and names itself for it.
func TestTopCommitReposPublicOnly(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	p := &github.Profile{
		Login:        "me",
		HiddenOwners: map[string]bool{"hidden-org": true},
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
	for _, want := range []string{"Top Repos by Commits", "public · last year", ">golang/go<", ">ghglance<"} {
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
