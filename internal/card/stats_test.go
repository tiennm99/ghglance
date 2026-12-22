package card

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tiennm99/ghglance/v3/internal/github"
	"github.com/tiennm99/ghglance/v3/internal/theme"
)

func renderCard(t *testing.T, c Card, p *github.Profile) string {
	t.Helper()
	th, ok := theme.Lookup("dracula")
	if !ok {
		t.Fatal("dracula theme missing")
	}
	data, err := c.SVG(p, th)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestStatsGrid pins each slot's position and the profile field behind its
// all-time number and its last-year detail.
func TestStatsGrid(t *testing.T) {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	out := renderCard(t, statsCard{}, &github.Profile{
		DailyContributionsAllTime: series(start, 5000, 0, 11), DailyContributions: series(start, 0, 11),
		TotalCommitsAllTime: 4012, TotalCommits: 13,
		TotalPRs: 40, TotalPRsLastYear: 14,
		TotalIssues: 50, TotalIssuesLastYear: 15,
		TotalReviewsAllTime: 60, TotalReviews: 16,
		TotalStars: 70,
	})
	slots := []struct {
		cx, y                int
		value, label, detail string
	}{
		{56, 66, "5,011", "Contributions", "11 last year"},
		{169, 66, "4,012", "Commits", "13 last year"},
		{282, 66, "40", "PRs", "14 last year"},
		{56, 148, "50", "Issues", "15 last year"},
		{169, 148, "60", "PR reviews", "16 last year"},
		{282, 148, "70", "Stars", ""},
	}
	last := -1
	for _, s := range slots {
		for _, line := range []struct {
			y, size int
			text    string
		}{{s.y, fontHero, s.value}, {s.y + 22, fontBody, s.label}, {s.y + 40, fontNote, s.detail}} {
			prefix := fmt.Sprintf(`<text x="%d" y="%d" font-size="%d" `, s.cx, line.y, line.size)
			_, rest, found := strings.Cut(out, prefix)
			if line.text == "" {
				if found {
					t.Errorf("%s should have no detail line", s.label)
				}
				continue
			}
			tag, _, _ := strings.Cut(rest, "</text>")
			if !strings.HasSuffix(tag, ">"+line.text) {
				t.Errorf("text at (%d, %d) = %q, want %q", s.cx, line.y, tag, line.text)
			}
		}
		i := strings.Index(out, ">"+s.label+"<")
		if i < last {
			t.Errorf("%q is out of order", s.label)
		}
		last = i
	}
	if !strings.Contains(out, ">all time<") {
		t.Error("missing the all-time note")
	}
	for _, gone := range []string{"Total", "merged", "others", "contributed"} {
		if strings.Contains(out, gone) {
			t.Errorf("stats card prints %q", gone)
		}
	}
}

func TestStatsCompactsFromHundredThousand(t *testing.T) {
	out := renderCard(t, statsCard{}, &github.Profile{
		TotalCommitsAllTime: 123_456, TotalCommits: 100_000,
		TotalPRs: 99_999, TotalPRsLastYear: 99_999,
	})
	for _, want := range []string{">123k<", ">100k last year<", ">99,999<", ">99,999 last year<"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

// TestDonutHoleCommits checks that the hole prints the commits behind the
// percentages, and nothing when there are none.
func TestDonutHoleCommits(t *testing.T) {
	stats := []github.LangStat{{Name: "Go", Value: 3}, {Name: "JS", Value: 1}}
	for n, want := range map[int][]string{1: {">1<", ">commit<"}, 8_683: {">8.7k<", ">commits<"}} {
		out := renderCard(t, mostCommitLanguageCard{}, &github.Profile{CommitsByLanguage: stats, CommitsWithLanguage: n})
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%d commits: missing %q in:\n%s", n, w, out)
			}
		}
	}
	out := renderCard(t, mostCommitLanguageCard{}, &github.Profile{CommitsByLanguage: stats})
	if strings.Contains(out, ">commits<") || strings.Contains(out, `font-size="28"`) {
		t.Errorf("no commit count should leave the hole empty; got:\n%s", out)
	}
}
