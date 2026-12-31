// ghglance generates SVG cards summarizing a GitHub user's profile.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	// Embedded IANA database as the fallback when the host's zoneinfo is
	// missing or trimmed: GitHub runners lack legacy names such as
	// Asia/Saigon, and without this -tz silently fell back to UTC there.
	_ "time/tzdata"

	"github.com/tiennm99/ghglance/v4/internal/card"
	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
)

func main() {
	var (
		user        = flag.String("user", "", "GitHub username (required)")
		token       = flag.String("token", "", "GitHub token (default: env GITHUB_TOKEN)")
		out         = flag.String("out", "output", "output directory")
		themesFlag  = flag.String("themes", "dracula", "comma-separated theme ids, or 'all'")
		tzName      = flag.String("tz", "UTC", "IANA timezone for the punch card's commit hours, e.g. Asia/Ho_Chi_Minh")
		startOfWeek = flag.String("start-of-week", "sunday", "first day of week for heatmap and punch-card rows and the best-week record (sunday|monday|tuesday|…)")
		listThemes  = flag.Bool("list-themes", false, "print available theme ids and exit")
	)
	flag.Parse()
	// Not the flag's default value: the usage text prints defaults.
	if *token == "" {
		*token = os.Getenv("GITHUB_TOKEN")
	}

	if *listThemes {
		for _, id := range theme.IDs() {
			fmt.Println(id)
		}
		return
	}

	// In a GitHub Actions run, workflow commands turn warnings and the fatal
	// error into annotations on the run's summary page.
	inActions := os.Getenv("GITHUB_ACTIONS") == "true"
	fail := func(code int, msg string) {
		reportError(os.Stdout, os.Stderr, inActions, msg)
		os.Exit(code)
	}

	if *user == "" {
		fmt.Fprintln(os.Stderr, "error: -user is required")
		flag.Usage()
		os.Exit(2)
	}

	if *token == "" {
		fail(2, "no GitHub token: set -token or GITHUB_TOKEN (GitHub's GraphQL API refuses anonymous requests)")
	}

	selected, err := resolveThemes(*themesFlag)
	if err != nil {
		fail(2, err.Error())
	}

	loc, err := time.LoadLocation(*tzName)
	if err != nil {
		fail(2, fmt.Sprintf("unknown timezone %q", *tzName))
	}

	weekStart, err := github.ParseWeekday(*startOfWeek)
	if err != nil {
		fail(2, err.Error())
	}

	own, err := github.ParseOwnOwners(github.DefaultOwnOwners)
	if err != nil {
		fail(2, err.Error())
	}

	// Fixed fetch deadline; Ctrl-C cancels in-flight HTTP requests cleanly.
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		cancel()
	}()

	client := github.NewClient(*token)
	started := time.Now()
	profile, err := github.Collect(ctx, client, *user, github.CollectConfig{
		Options: github.FetchOptions{
			IncludeForks:      true,
			IncludePrivate:    true,
			PublicCommitRepos: true,
		},
		Location:       loc,
		WeekStart:      weekStart,
		CommitsPerRepo: commitsPerRepo,
		OwnOwners:      own,
		// A partial fetch must never overwrite the cards of a complete run.
		Strict:           true,
		StrictCardStages: true,
		// Author date is when the work happened; rebases and squash merges
		// move the commit date.
		DateBy: github.AuthorDate,
		Warnf: func(format string, args ...any) {
			msg := fmt.Sprintf(format, args...)
			if inActions {
				fmt.Printf("::warning title=ghglance::%s\n", escapeWorkflowData(msg))
			}
			fmt.Fprintf(os.Stderr, "warn: %s\n", msg)
		},
	})
	fmt.Println(fetchSummary(client.Stats(), time.Since(started)))
	if err != nil {
		fail(1, err.Error())
	}

	for _, t := range selected {
		if err := card.RenderAll(profile, t, *out); err != nil {
			fail(1, fmt.Sprintf("render %s: %v", t.ID, err))
		}
		fmt.Printf("wrote %s/%s/\n", *out, t.ID)
	}
}

// Fixed fetch settings. They used to be options; one good value each keeps
// the Action simple.
const (
	// fetchTimeout caps the whole fetch, well inside a job's default limit.
	fetchTimeout = 30 * time.Minute
	// commitsPerRepo caps last-year commits sampled per repo for the punch
	// card and the commit-language card.
	commitsPerRepo = 500
)

// fetchSummary is the one line printed after the fetch: how many API
// requests it sent, how long it took and, when GitHub said, how much of the
// hourly rate limit is used so far (by every run on that token, not just
// this one).
func fetchSummary(s github.StatsSnapshot, took time.Duration) string {
	line := fmt.Sprintf("fetched in %s with %d API requests", took.Round(time.Second), s.Requests)
	if s.HaveRateLimit {
		line += fmt.Sprintf("; %s rate limit used %d of %d this hour", s.RateLimitResource, s.RateLimitUsed, s.RateLimit)
	}
	return line
}

// reportError prints a fatal error to stderr and, in an Actions run, as an
// annotation on stdout, where the runner reads workflow commands.
func reportError(stdout, stderr io.Writer, inActions bool, msg string) {
	if inActions {
		_, _ = fmt.Fprintf(stdout, "::error title=ghglance::%s\n", escapeWorkflowData(msg))
	}
	_, _ = fmt.Fprintf(stderr, "error: %s\n", msg)
}

// escapeWorkflowData escapes a message for a workflow command, as GitHub's
// toolkit does, so a newline or percent sign cannot end or forge one.
func escapeWorkflowData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

func resolveThemes(spec string) ([]theme.Theme, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("no themes specified")
	}
	if spec == "all" {
		ids := theme.IDs()
		out := make([]theme.Theme, 0, len(ids))
		for _, id := range ids {
			if t, ok := theme.Lookup(id); ok {
				out = append(out, t)
			}
		}
		return out, nil
	}
	var out []theme.Theme
	for _, id := range strings.Split(spec, ",") {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		t, ok := theme.Lookup(id)
		if !ok {
			return nil, fmt.Errorf("unknown theme %q, want one of: %s", id, strings.Join(theme.IDs(), ", "))
		}
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no valid themes")
	}
	return out, nil
}
