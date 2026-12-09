package main

import (
	"go/parser"
	"go/token"
	"strconv"
	"testing"
	"time"

	"github.com/tiennm99/ghglance/v2/internal/github"
)

// TestEmbedsTZData guards the blank import of time/tzdata. A host's zoneinfo
// can lack legacy names (GitHub's runners have no Asia/Saigon), and Go only
// falls back to its embedded database, which keeps those aliases, when the
// binary links it in. The host lookup cannot be switched off from a test, so
// the import itself is what this checks.
func TestEmbedsTZData(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parse main.go: %v", err)
	}
	found := false
	for _, imp := range f.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		if path == "time/tzdata" && imp.Name != nil && imp.Name.Name == "_" {
			found = true
		}
	}
	if !found {
		t.Fatal(`main.go must blank-import "time/tzdata"`)
	}
	for _, name := range []string{"Asia/Saigon", "Asia/Ho_Chi_Minh"} {
		if _, err := time.LoadLocation(name); err != nil {
			t.Errorf("LoadLocation(%q): %v", name, err)
		}
	}
}

func TestFetchSummary(t *testing.T) {
	got := fetchSummary(github.StatsSnapshot{Requests: 275, HaveRateLimit: true, RateLimitResource: "graphql", RateLimitUsed: 300, RateLimit: 5000}, 161400*time.Millisecond)
	want := "fetched in 2m41s with 275 API requests; graphql rate limit used 300 of 5000 this hour"
	if got != want {
		t.Errorf("fetchSummary = %q, want %q", got, want)
	}
	if got := fetchSummary(github.StatsSnapshot{Requests: 3}, time.Second); got != "fetched in 1s with 3 API requests" {
		t.Errorf("fetchSummary without rate limit = %q", got)
	}
}

func TestEscapeWorkflowData(t *testing.T) {
	if got := escapeWorkflowData("50% done\n::error::x\r"); got != "50%25 done%0A::error::x%0D" {
		t.Errorf("escapeWorkflowData = %q", got)
	}
}
