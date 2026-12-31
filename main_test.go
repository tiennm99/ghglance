package main

import (
	"errors"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tiennm99/ghglance/v4/internal/github"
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

func TestReportError(t *testing.T) {
	for _, inActions := range []bool{false, true} {
		var stdout, stderr strings.Builder
		reportError(&stdout, &stderr, inActions, "50% done\nx")
		want := ""
		if inActions {
			want = "::error title=ghglance::50%25 done%0Ax\n"
		}
		if stdout.String() != want || stderr.String() != "error: 50% done\nx\n" {
			t.Errorf("in Actions %v: stdout %q, stderr %q", inActions, stdout.String(), stderr.String())
		}
	}
}

// TestOptionErrorsAnnotate: a bad option, such as a theme v4 removed, shows its
// reason on the run's summary page.
func TestOptionErrorsAnnotate(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	for _, args := range []string{"-themes nord", "-tz Nope", "-start-of-week x"} {
		out, code := runCLI(t, "-user octocat "+args, "sentinel-token")
		if code != 2 || !strings.Contains(out, "::error title=ghglance::") {
			t.Errorf("%q: exit %d, output %q; want exit 2 and an annotation", args, code, out)
		}
	}
}

// TestMain runs the CLI itself when a test re-executes this binary.
func TestMain(m *testing.M) {
	if args := os.Getenv("GHGLANCE_TEST_ARGS"); args != "" {
		os.Args = append([]string{"ghglance"}, strings.Fields(args)...)
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runCLI(t *testing.T, args, token string) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "GHGLANCE_TEST_ARGS="+args, "GITHUB_TOKEN="+token)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("run %q: %v", args, err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

// TestUsageHidesToken: the usage text prints flag defaults, so the token from
// the environment must not be one.
func TestUsageHidesToken(t *testing.T) {
	for _, args := range []string{"-themes dracula", "-no-such-flag", "-h"} {
		out, _ := runCLI(t, args, "sentinel-token")
		if !strings.Contains(out, "-token") {
			t.Errorf("%q printed no usage:\n%s", args, out)
		}
		if strings.Contains(out, "sentinel-token") {
			t.Errorf("%q printed the token", args)
		}
	}
}

func TestMissingTokenIsUsageError(t *testing.T) {
	out, code := runCLI(t, "-user octocat", "")
	if code != 2 || !strings.Contains(out, "no GitHub token") {
		t.Errorf("exit %d, output %q; want exit 2 naming the missing token", code, out)
	}
	if out, code := runCLI(t, "-list-themes", ""); code != 0 || !strings.Contains(out, "dracula") {
		t.Errorf("-list-themes without a token: exit %d, output %q", code, out)
	}
}
