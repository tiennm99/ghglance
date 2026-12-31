package card

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
)

func recentRepo(owner, name string, total int) github.RecentRepo {
	return github.RecentRepo{Repo: github.RepoInfo{Owner: owner, Name: name}, Weeks: [12]int{11: total}, Total: total}
}

// TestRecentFocusHidesPrivateAndHiddenOrgRepos keeps names the user does not
// show publicly off the card, and lets the repos behind them move up.
func TestRecentFocusHidesPrivateAndHiddenOrgRepos(t *testing.T) {
	secret := recentRepo("me", "secret-work", 901)
	secret.Repo.IsPrivate = true
	p := &github.Profile{
		Login:        "me",
		HiddenOwners: map[string]bool{"hidden-org": true},
		RecentRepos:  []github.RecentRepo{secret, recentRepo("Hidden-Org", "novel", 802), recentRepo("golang", "go", 9)},
	}
	for i := 0; i < 8; i++ {
		p.RecentRepos = append(p.RecentRepos, recentRepo("me", fmt.Sprintf("own-%d", i), 8-i))
	}
	out := renderCard(t, recentFocusCard{}, p)
	for _, gone := range []string{"secret-work", "idden", "novel", ">901<", ">802<", "own-6"} {
		if strings.Contains(out, gone) {
			t.Errorf("card shows %q", gone)
		}
	}
	for _, want := range []string{`<text x="34" y="55" `, ">golang/go<", ">own-0<", ">own-5<", ">public · last 12 weeks<"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// TestRecentFocusLongNames keeps the repo's own name readable when the owner
// takes up the column.
func TestRecentFocusLongNames(t *testing.T) {
	p := &github.Profile{Login: "me"}
	for _, c := range []struct{ owner, name, want string }{
		{"golang", "go", "golang/go"},
		{"kubernetes", "kubernetes", "kubernet…/kubernetes"},
		{"some-very-long-organisation", "api", "some-very-long-…/api"},
		{"some-very-long-organisation", "web", "some-very-long-…/web"},
		{"kubernetes-sigs", "website-docs", "kubern…/website-docs"},
		{"org", "a-really-long-repository-name", "…/a-really-long-rep…"},
		{"me", "a-really-long-repository-name", "a-really-long-repos…"},
	} {
		if got := recentRepoName(github.RepoInfo{Owner: c.owner, Name: c.name}, p); got != c.want {
			t.Errorf("%s/%s prints as %q, want %q", c.owner, c.name, got, c.want)
		}
	}
}

func TestRecentFocusCappedLabel(t *testing.T) {
	cases := []struct {
		total  int
		capped bool
		want   string
	}{{500, true, "500+"}, {500, false, "500"}, {1_234, false, "1,234"}, {99_999, true, "99,999+"}, {1_199_988, true, "1.2M+"}}
	for _, c := range cases {
		r := recentRepo("me", "r", c.total)
		r.Capped = c.capped
		if out := renderCard(t, recentFocusCard{}, &github.Profile{RecentRepos: []github.RecentRepo{r}}); !strings.Contains(out, ">"+c.want+"<") {
			t.Errorf("total %d (capped %v): missing %q", c.total, c.capped, c.want)
		}
	}
}

func TestRecentFocusEmptyState(t *testing.T) {
	secret := recentRepo("me", "secret-work", 5)
	secret.Repo.IsPrivate = true
	for _, repos := range [][]github.RecentRepo{nil, {secret}} {
		if out := renderCard(t, recentFocusCard{}, &github.Profile{RecentRepos: repos}); !strings.Contains(out, ">No public commits in the last 12 weeks.<") {
			t.Errorf("want the empty state; got:\n%s", out)
		}
	}
}

// TestRecentFocusGeometry checks that each row's bars scale to its own peak,
// quiet weeks keep a faint stub, and the name, bar and total columns stay
// apart at the body-font estimate.
func TestRecentFocusGeometry(t *testing.T) {
	th, _ := theme.Lookup("dracula")
	small := recentRepo("me", "small", 0)
	small.Weeks, small.Total = [12]int{0: 2, 11: 4}, 6
	big := recentRepo("me", "big", 400)
	big.Repo.PrimaryColor = "#00ADD8"
	out := renderCard(t, recentFocusCard{}, &github.Profile{Login: "me", RecentRepos: []github.RecentRepo{big, small}})

	quiet := mixHex(th.Background, th.Accent, 0.25)
	var want []svgRect
	for row, y := range []float64{55, 75} {
		for w := 0; w < 12; w++ {
			r := svgRect{186 + 7*float64(w), y - 1, 6, 1, quiet}
			switch {
			case w == 11:
				r.y, r.h, r.fill = y-12, 12, th.Accent
			case row == 1 && w == 0:
				r.y, r.h, r.fill = y-6, 6, th.Accent
			}
			want = append(want, r)
		}
	}
	if got := parseRects(out)[1:]; !slices.Equal(got, want) { // [0] is the frame
		t.Errorf("bars = %+v, want %+v", got, want)
	}
	for _, s := range []string{`<circle cx="24" cy="51" r="4" fill="#00ADD8"/>`, `<text x="34" y="75" `, `<text x="320" y="75" `} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q", s)
		}
	}

	if end := recentNameX + textWidth(strings.Repeat("x", recentNameMax), fontBody); end > recentBarX {
		t.Errorf("the longest name ends at %.1f, past the bars' start", end)
	}
	barEnd := float64(recentBarX + 11*recentBarDX + recentBarW)
	if start := barRowValueX - textWidth("99,999+", fontBody); start < barEnd {
		t.Errorf("the widest total starts at %.1f, before the bars' end at %.1f", start, barEnd)
	}
}
