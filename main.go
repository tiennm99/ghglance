// ghglance generates SVG cards summarizing a GitHub user's profile.
package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	// Embedded IANA database as the fallback when the host's zoneinfo is
	// missing or trimmed: GitHub runners lack legacy names such as
	// Asia/Saigon, and without this -tz silently fell back to UTC there.
	_ "time/tzdata"

	"github.com/tiennm99/ghglance/v2/internal/card"
	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
	"github.com/tiennm99/ghglance/v2/internal/web"
)

func main() {
	var (
		user           = flag.String("user", "", "GitHub username (required)")
		token          = flag.String("token", os.Getenv("GITHUB_TOKEN"), "GitHub token (or env GITHUB_TOKEN); not used by -serve, which runs every generation on the visitor's sign-in or pasted token")
		out            = flag.String("out", "output", "output directory")
		themesFlag     = flag.String("themes", "dracula", "comma-separated theme ids, or 'all'")
		tzName         = flag.String("tz", "Local", "IANA timezone for the punch card's commit hours, e.g. Asia/Ho_Chi_Minh")
		topRepos       = flag.Int("top-repos", 0, "optional cap on seed repos probed for last-year commit history, keeping the most recently active ones (0 = unlimited)")
		perRepo        = flag.Int("commits-per-repo", 500, "max last-year commits sampled per repo, 0 = every commit from the last year")
		includeForks   = flag.Bool("include-forks", true, "include forked repos in stats and commit probing")
		includePrivate = flag.Bool("include-private", true, "include private repos in repo lists, stars, languages and commit sampling (requires PAT with repo scope; silently no-op otherwise); contribution totals reflect whatever the token can read")
		includeOrgs    = flag.Bool("include-org-repos", false, "count org-owned repos you administer toward stars, repo count, languages-by-size and top-starred")
		ownOwners      = flag.String("own-owners", github.DefaultOwnOwners, "owners whose repos are not outside for the outside-PRs card, comma-separated; @orgs = every org you belong to that the token can see (empty = only -user)")
		publicCommits  = flag.Bool("public-commit-repos", false, "list only public repos on the top-repos-by-commits card, titled Top Public Repos by Commits; repos of orgs whose membership you keep private are left out too")
		outsideForks   = flag.Bool("outside-prs-from-forks", false, "count only outside PRs opened from a fork in your own profile; PRs from branches elsewhere, or from forks since deleted, are left out")
		strict         = flag.Bool("strict", false, "exit with an error instead of writing cards when any fetch stage fails, so cards from an earlier complete run stay")
		authorDate     = flag.Bool("author-date", false, "date commits on the punch card and most-commit-language card by author date (when the change was written) instead of commit date (when it last landed, moved by rebases)")
		timeout        = flag.Duration("timeout", 30*time.Minute, "overall deadline for fetch phase; per generation job under -serve (0 = no limit)")
		startOfWeek    = flag.String("start-of-week", "sunday", "first day of week for heatmap and punch-card rows and the best-week record (sunday|monday|tuesday|…)")
		listThemes     = flag.Bool("list-themes", false, "print available theme ids and exit")
		serve          = flag.String("serve", "", "run the web UI on this address (e.g. :8080) instead of generating once")
		dataDir        = flag.String("data-dir", "data", "web UI: directory holding generated cards")
		cooldown       = flag.Duration("cooldown", 6*time.Hour, "web UI: minimum age of a user's cards before a sign-in or token for another account can regenerate them")
		retention      = flag.Duration("retention", 24*time.Hour, "web UI: delete a user's generated cards this long after they were generated (0 = keep forever)")
		workers        = flag.Int("workers", 2, "web UI: concurrent generation jobs")
		// Empty defaults keep the secret out of -help; the env fallback is
		// applied after parsing.
		oauthID     = flag.String("oauth-client-id", "", "web UI, required: GitHub OAuth App client ID for \"Sign in with GitHub\" (or env GHGLANCE_OAUTH_CLIENT_ID)")
		oauthSecret = flag.String("oauth-client-secret", "", "web UI, required: GitHub OAuth App client secret (or env GHGLANCE_OAUTH_CLIENT_SECRET)")
		publicURL   = flag.String("public-url", "", "web UI, required: external origin, e.g. https://ghglance.example.com; the OAuth callback is <public-url>/auth/callback (or env GHGLANCE_PUBLIC_URL)")
	)
	flag.Parse()

	if *listThemes {
		for _, id := range theme.IDs() {
			fmt.Println(id)
		}
		return
	}

	if *serve != "" {
		oauth := web.OAuthConfig{
			ClientID:     cmp.Or(*oauthID, os.Getenv("GHGLANCE_OAUTH_CLIENT_ID")),
			ClientSecret: cmp.Or(*oauthSecret, os.Getenv("GHGLANCE_OAUTH_CLIENT_SECRET")),
			PublicURL:    cmp.Or(*publicURL, os.Getenv("GHGLANCE_PUBLIC_URL")),
		}
		if missing := missingOAuthSettings(oauth); len(missing) > 0 {
			fmt.Fprintf(os.Stderr, "error: -serve requires sign in with GitHub; set %s\n", strings.Join(missing, ", "))
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		err := web.Run(ctx, web.Config{
			Addr:       *serve,
			DataDir:    *dataDir,
			Cooldown:   *cooldown,
			Retention:  *retention,
			Workers:    *workers,
			JobTimeout: *timeout,
			OAuth:      oauth,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *user == "" {
		fmt.Fprintln(os.Stderr, "error: -user is required")
		flag.Usage()
		os.Exit(2)
	}

	selected, err := resolveThemes(*themesFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	loc, err := time.LoadLocation(*tzName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warn: unknown timezone %q, falling back to UTC\n", *tzName)
		loc = time.UTC
	}

	weekStart, err := github.ParseWeekday(*startOfWeek)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warn: %v, falling back to Sunday\n", err)
		weekStart = time.Sunday
	}

	own, err := github.ParseOwnOwners(*ownOwners)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	opts := github.FetchOptions{
		IncludeForks:      *includeForks,
		IncludePrivate:    *includePrivate,
		IncludeOrgRepos:   *includeOrgs,
		PublicCommitRepos: *publicCommits,
	}

	// Overall fetch budget. Ctrl-C cancels in-flight HTTP requests cleanly.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if *timeout > 0 {
		var cancelTimeout context.CancelFunc
		ctx, cancelTimeout = context.WithTimeout(ctx, *timeout)
		defer cancelTimeout()
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		cancel()
	}()

	dateBy := github.CommitterDate
	if *authorDate {
		dateBy = github.AuthorDate
	}
	// In a GitHub Actions run, workflow commands turn warnings and the fatal
	// error into annotations on the run's summary page.
	inActions := os.Getenv("GITHUB_ACTIONS") == "true"
	client := github.NewClient(*token)
	started := time.Now()
	profile, err := github.Collect(ctx, client, *user, github.CollectConfig{
		Options:          opts,
		Location:         loc,
		WeekStart:        weekStart,
		TopRepos:         *topRepos,
		CommitsPerRepo:   *perRepo,
		OwnOwners:        own,
		OutsideFromForks: *outsideForks,
		Strict:           *strict,
		StrictCardStages: *strict,
		DateBy:           dateBy,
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
		if inActions {
			fmt.Printf("::error title=ghglance::%s\n", escapeWorkflowData(err.Error()))
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	for _, t := range selected {
		if err := card.RenderAll(profile, t, *out); err != nil {
			fmt.Fprintf(os.Stderr, "error: render %s: %v\n", t.ID, err)
			os.Exit(1)
		}
		fmt.Printf("wrote %s/%s/\n", *out, t.ID)
	}
}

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

// escapeWorkflowData escapes a message for a workflow command, as GitHub's
// toolkit does, so a newline or percent sign cannot end or forge one.
func escapeWorkflowData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

// missingOAuthSettings names each empty sign-in setting as its flag and
// environment variable.
func missingOAuthSettings(c web.OAuthConfig) []string {
	var missing []string
	if c.ClientID == "" {
		missing = append(missing, "-oauth-client-id (GHGLANCE_OAUTH_CLIENT_ID)")
	}
	if c.ClientSecret == "" {
		missing = append(missing, "-oauth-client-secret (GHGLANCE_OAUTH_CLIENT_SECRET)")
	}
	if c.PublicURL == "" {
		missing = append(missing, "-public-url (GHGLANCE_PUBLIC_URL)")
	}
	return missing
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
			return nil, fmt.Errorf("unknown theme %q (use -list-themes)", id)
		}
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no valid themes")
	}
	return out, nil
}
