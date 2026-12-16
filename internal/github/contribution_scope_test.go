package github

import (
	"testing"
	"time"
)

func TestContributionWindowsFullYear(t *testing.T) {
	now := time.Date(2026, 8, 13, 0, 0, 0, 0, time.UTC)
	got := contributionWindows(2024, now)
	if len(got) != 4 {
		t.Fatalf("want 4 quarters for a completed year, got %d", len(got))
	}

	wantStarts := []string{"2024-01-01", "2024-04-01", "2024-07-01", "2024-10-01"}
	wantEnds := []string{"2024-03-31", "2024-06-30", "2024-09-30", "2024-12-31"}
	for i, w := range got {
		if s := w[0].Format("2006-01-02"); s != wantStarts[i] {
			t.Errorf("quarter %d start = %s, want %s", i, s, wantStarts[i])
		}
		if e := w[1].Format("2006-01-02"); e != wantEnds[i] {
			t.Errorf("quarter %d end = %s, want %s", i, e, wantEnds[i])
		}
	}

	// Windows must not overlap, or days would be counted twice in the
	// all-time contribution series.
	for i := 1; i < len(got); i++ {
		if !got[i][0].After(got[i-1][1]) {
			t.Errorf("quarter %d starts at/before the end of quarter %d", i, i-1)
		}
	}
}

func TestContributionWindowsCurrentYearStopsAtNow(t *testing.T) {
	now := time.Date(2026, 8, 13, 10, 30, 0, 0, time.UTC)
	got := contributionWindows(2026, now)
	if len(got) != 3 {
		t.Fatalf("want 3 quarters through August, got %d", len(got))
	}
	if last := got[2][1]; !last.Equal(now) {
		t.Errorf("final window end = %s, want clamped to now (%s)", last, now)
	}
}

func TestContributionWindowsFutureYearIsEmpty(t *testing.T) {
	now := time.Date(2026, 8, 13, 0, 0, 0, 0, time.UTC)
	if got := contributionWindows(2027, now); len(got) != 0 {
		t.Fatalf("want no windows for a future year, got %d", len(got))
	}
}

func TestOwnedByUserKeepsOnlyOwnNamespace(t *testing.T) {
	repo := func(owner string) repoNode {
		r := repoNode{Name: "x"}
		r.Owner = &struct {
			Login string `json:"login"`
		}{Login: owner}
		return r
	}
	if !ownedByUser(repo("tiennm99"), "tiennm99") {
		t.Error("own repo dropped")
	}
	if ownedByUser(repo("some-org"), "tiennm99") {
		t.Error("org repo kept")
	}
}

func TestMonthWindowsCoverQuarterExactly(t *testing.T) {
	from := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 6, 30, 23, 59, 59, 0, time.UTC)
	got := monthWindows(from, to)
	if len(got) != 3 {
		t.Fatalf("want 3 months in a quarter, got %d", len(got))
	}
	if !got[0][0].Equal(from) {
		t.Errorf("first month starts at %s, want %s", got[0][0], from)
	}
	if !got[len(got)-1][1].Equal(to) {
		t.Errorf("last month ends at %s, want the quarter's end %s", got[len(got)-1][1], to)
	}
	for i := 1; i < len(got); i++ {
		if !got[i][0].After(got[i-1][1]) {
			t.Errorf("month %d overlaps month %d", i, i-1)
		}
	}
}

func TestMonthWindowsClampPartialFinalMonth(t *testing.T) {
	// A current quarter clamped to "now" mid-month must not hand back a
	// window running past it.
	from := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, 8, 13, 10, 30, 0, 0, time.UTC)
	got := monthWindows(from, now)
	if len(got) != 2 {
		t.Fatalf("want July + partial August, got %d", len(got))
	}
	if !got[1][1].Equal(now) {
		t.Errorf("final month ends at %s, want clamped to %s", got[1][1], now)
	}
}
