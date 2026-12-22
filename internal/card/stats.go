package card

import (
	"strings"

	"github.com/tiennm99/ghglance/v3/internal/github"
	"github.com/tiennm99/ghglance/v3/internal/theme"
)

type statsCard struct{}

func (statsCard) Filename() string { return "stats.svg" }

// SVG renders six all-time counts as two rows of headline numbers, each with
// its last-year figure underneath. Stars have none: a repo's star count
// carries no dates.
func (statsCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	var b strings.Builder
	b.WriteString(header(t, "Stats", "all time"))
	// The rows sit as far apart as the frame allows, so the details of the
	// first read with their own numbers and not with those below.
	writeHeroes(&b, []hero{
		statHero("Contributions", sumContributions(p.DailyContributionsAllTime), sumContributions(p.DailyContributions)),
		statHero("Commits", p.TotalCommitsAllTime, p.TotalCommits),
		statHero("PRs", p.TotalPRs, p.TotalPRsLastYear),
	}, 66, t)
	writeHeroes(&b, []hero{
		statHero("Issues", p.TotalIssues, p.TotalIssuesLastYear),
		statHero("PR reviews", p.TotalReviewsAllTime, p.TotalReviews),
		{value: heroInt(p.TotalStars), label: "Stars"},
	}, 148, t)
	b.WriteString(footer)
	return []byte(b.String()), nil
}

func statHero(label string, allTime, lastYear int) hero {
	return hero{value: heroInt(allTime), label: label, detail: heroInt(lastYear) + " last year"}
}

func sumContributions(days []github.DailyContribution) int {
	total := 0
	for _, d := range days {
		total += d.Count
	}
	return total
}
