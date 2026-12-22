//go:build live

package github_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/tiennm99/ghglance/v4/internal/card"
	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
)

// TestLiveEquivalence fetches one account three times at one pinned moment,
// serial / request-saving / serial, and wants the request-saving run to give
// the same Profile and the same SVG bytes as the two serial runs. Every
// exported Profile field is compared; pathAggregates must be among them, and
// the log names those that came back empty, since they prove nothing. It prints
// only field names and request counts, never repo names.
//
//	GHGLANCE_LIVE_TOKEN=... GHGLANCE_LIVE_USER=octocat \
//	  go test -tags live -count=1 -run TestLiveEquivalence -timeout 60m ./internal/github/
//
// Optional: GHGLANCE_LIVE_TOP_REPOS, GHGLANCE_LIVE_COMMITS_PER_REPO (default
// 0), GHGLANCE_LIVE_AUTHOR_DATE, GHGLANCE_LIVE_FORKS (default true),
// GHGLANCE_LIVE_TZ (default UTC), GHGLANCE_LIVE_ALL_SERIAL=1 for the
// serial/serial/serial run that proves the harness itself is quiet.
func TestLiveEquivalence(t *testing.T) {
	token, user := os.Getenv("GHGLANCE_LIVE_TOKEN"), os.Getenv("GHGLANCE_LIVE_USER")
	if token == "" || user == "" {
		t.Skip("set GHGLANCE_LIVE_TOKEN and GHGLANCE_LIVE_USER")
	}
	loc, err := time.LoadLocation(envOr("GHGLANCE_LIVE_TZ", "UTC"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := github.CollectConfig{
		Options: github.FetchOptions{
			IncludeForks:   envOr("GHGLANCE_LIVE_FORKS", "true") == "true",
			IncludePrivate: true,
		},
		Location:       loc,
		WeekStart:      time.Monday,
		CommitsPerRepo: envInt(t, "GHGLANCE_LIVE_COMMITS_PER_REPO", 0),
		OwnOwners:      github.OwnOwners{Orgs: true},
		Strict:         true,
	}
	if os.Getenv("GHGLANCE_LIVE_AUTHOR_DATE") == "true" {
		cfg.DateBy = github.AuthorDate
	}
	now := time.Now()
	allSerial := os.Getenv("GHGLANCE_LIVE_ALL_SERIAL") == "1"

	run := func(label string, serial bool) (string, map[string][]byte, map[string]json.RawMessage) {
		c := github.NewClient(token)
		github.SetSerialFetch(c, serial)
		github.SetNow(c, now)
		var warned []string
		// The format string carries no repo names; the arguments might.
		cfg.Warnf = func(format string, _ ...any) { warned = append(warned, format) }
		started := time.Now()
		p, err := github.Collect(context.Background(), c, user, cfg)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if len(warned) > 0 {
			t.Fatalf("%s: warnings %q; equivalence holds only for warning-free runs, rerun", label, warned)
		}
		t.Logf("%s: %d requests in %s", label, c.Stats().Requests, time.Since(started).Round(time.Second))
		// Seed order may differ when no cap is set; an empty list and no list
		// mean the same.
		if len(p.SeedRepos) == 0 {
			p.SeedRepos = nil
		}
		sort.Slice(p.SeedRepos, func(i, j int) bool {
			return p.SeedRepos[i].Owner+"/"+p.SeedRepos[i].Name < p.SeedRepos[j].Owner+"/"+p.SeedRepos[j].Name
		})
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		th, _ := theme.Lookup("dracula")
		if err := card.RenderAll(p, th, dir); err != nil {
			t.Fatal(err)
		}
		svgs := map[string][]byte{}
		files, _ := filepath.Glob(filepath.Join(dir, "dracula", "*.svg"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			svgs[filepath.Base(f)] = b
		}
		return label, svgs, fields
	}

	_, svgA, profA := run("serial 1", true)
	_, svgB, profB := run(map[bool]string{true: "serial 2", false: "request-saving"}[allSerial], allSerial)
	_, svgC, profC := run("serial 3", true)

	for _, name := range pathAggregates {
		v, ok := profB[name]
		if !ok {
			t.Errorf("FAIL: %s is not among the compared Profile fields", name)
			continue
		}
		if s := string(v); s == "0" || s == "null" || s == "[]" {
			t.Logf("%s is empty on this account, so its comparison proves nothing", name)
		}
	}
	if diff := diffFields(profA, profC); len(diff) > 0 || !sameSVGs(svgA, svgC) {
		t.Skipf("inconclusive: the account changed between the serial runs (fields %v); rerun", diff)
	}
	if diff := diffFields(profA, profB); len(diff) > 0 {
		t.Errorf("FAIL: Profile fields differ: %v", diff)
	}
	if !sameSVGs(svgA, svgB) {
		for name := range svgA {
			if !bytes.Equal(svgA[name], svgB[name]) {
				t.Errorf("FAIL: %s differs", name)
			}
		}
	}
	if len(svgA) == 0 {
		t.Error("no cards rendered")
	}
}

// pathAggregates are the Profile fields that both the serial and the
// request-saving fetch paths build, each with its own code.
var pathAggregates = []string{
	"TotalCommitsAllTime", "TotalReviewsAllTime", "DailyContributionsAllTime",
	"PunchCard", "CommitsByLanguage", "CommitsWithLanguage", "RecentRepos",
}

func diffFields(a, b map[string]json.RawMessage) []string {
	var out []string
	for k, v := range a {
		if !bytes.Equal(v, b[k]) {
			out = append(out, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func sameSVGs(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !bytes.Equal(v, b[k]) {
			return false
		}
	}
	return true
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(t *testing.T, key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	return n
}
