package card

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/tiennm99/ghglance/v4/internal/github"
)

// TestNotableSortsByStars ranks by project stars, ties by name, and leaves
// the shared list in the merged-count order the outside-PRs card relies on.
func TestNotableSortsByStars(t *testing.T) {
	in := []github.OutsideRepo{
		{NameWithOwner: "z/tied", Merged: 21, Stars: 1_500},
		{NameWithOwner: "a/tied", Merged: 5, Stars: 1_500},
		{NameWithOwner: "golang/go", Merged: 1, Stars: 120_000, PrimaryColor: "#00ADD8"},
	}
	for i := 0; i < 6; i++ {
		in = append(in, github.OutsideRepo{NameWithOwner: fmt.Sprintf("s/small-%d", i), Merged: 1, Stars: 10 - i})
	}
	p := &github.Profile{Outside: &github.OutsidePRs{Merged: 33, TopRepos: slices.Clone(in)}}
	out := renderCard(t, notableContributionsCard{}, p)
	last := -1
	for _, want := range []string{
		`<circle cx="29" cy="51" r="4" fill="#00ADD8"/>`, ">golang/go<", ">120k ★<",
		">a/tied<", ">1.5k ★<", ">z/tied<", ">s/small-0<", ">s/small-3<",
	} {
		i := strings.Index(out, want)
		if i <= last {
			t.Errorf("%q is missing or out of order in:\n%s", want, out)
		}
		last = i
	}
	if strings.Contains(out, "small-4") {
		t.Error("more than seven rows")
	}
	if !strings.Contains(out, ">Notable Contributions<") {
		t.Error("the title should fit beside its note untruncated")
	}
	if !slices.Equal(p.Outside.TopRepos, in) {
		t.Error("the profile's own list was reordered")
	}
}

// TestNotableDropsHiddenOrgAndZeroStarRepos leaves a hidden org's repo out
// with its star count, which could identify it.
func TestNotableDropsHiddenOrgAndZeroStarRepos(t *testing.T) {
	out := renderCard(t, notableContributionsCard{}, &github.Profile{
		HiddenOwners: map[string]bool{"hidden-org": true},
		Outside: &github.OutsidePRs{Merged: 3, TopRepos: []github.OutsideRepo{
			{NameWithOwner: "Hidden-Org/novel", Merged: 1, Stars: 777},
			{NameWithOwner: "a/unstarred", Merged: 1},
			{NameWithOwner: "golang/go", Merged: 1, Stars: 5},
		}},
	})
	for _, gone := range []string{"idden", "novel", "777", "unstarred"} {
		if strings.Contains(out, gone) {
			t.Errorf("card shows %q", gone)
		}
	}
	if !strings.Contains(out, ">golang/go<") {
		t.Error("missing golang/go")
	}
}

func TestNotableEmptyStates(t *testing.T) {
	const none = ">No merged outside PRs in the last year.<"
	cases := []struct {
		outside *github.OutsidePRs
		want    string
	}{
		{nil, ">No data available.<"},
		{&github.OutsidePRs{Open: 2}, none},
		{&github.OutsidePRs{Merged: 1, TopRepos: []github.OutsideRepo{{NameWithOwner: "a/b", Merged: 1}}}, ">No starred projects to show.<"},
	}
	for _, c := range cases {
		if out := renderCard(t, notableContributionsCard{}, &github.Profile{Outside: c.outside}); !strings.Contains(out, c.want) {
			t.Errorf("%+v: missing %q in:\n%s", c.outside, c.want, out)
		}
	}

	// With every owner masked the card must neither claim there were no
	// merged PRs nor say why the list is empty.
	masked := &github.Profile{
		ShownOwners: map[string]bool{},
		Outside:     &github.OutsidePRs{Merged: 3, TopRepos: []github.OutsideRepo{{NameWithOwner: "acme/x", Merged: 3, Stars: 900}}},
	}
	out := renderCard(t, notableContributionsCard{}, masked)
	if !strings.Contains(out, ">No starred projects to show.<") || strings.Contains(out, none) || strings.Contains(out, "acme") || strings.Contains(out, "idden") {
		t.Errorf("masked repos: wrong empty state in:\n%s", out)
	}
}
