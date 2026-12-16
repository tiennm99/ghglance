package card

import (
	"fmt"
	"strings"
	"time"

	"github.com/tiennm99/ghglance/v3/internal/github"
	"github.com/tiennm99/ghglance/v3/internal/theme"
)

type profileCard struct{}

func (profileCard) Filename() string { return "profile-details.svg" }

// SVG renders the display name as the title, the login as its note, and one
// Octicon row per profile field the user filled in.
func (profileCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	var b strings.Builder
	title, note := cardTitle(p)
	b.WriteString(header(t, title, note))
	writeIconRows(&b, buildProfileRows(p), t)
	b.WriteString(footer)
	return []byte(b.String()), nil
}

// cardTitle is the display name with "@login" as the note, or the login
// alone when the profile has no name.
func cardTitle(p *github.Profile) (title, note string) {
	if p.Name == "" {
		return p.Login, ""
	}
	return p.Name, "@" + p.Login
}

// buildProfileRows lists the filled-in profile fields, then the join date,
// followers and repo count, which every profile has.
func buildProfileRows(p *github.Profile) []iconRow {
	var rows []iconRow
	if p.Company != "" {
		rows = append(rows, iconRow{icon: iconCompany, label: p.Company})
	}
	if p.Location != "" {
		rows = append(rows, iconRow{icon: iconLocation, label: p.Location})
	}
	if p.Website != "" {
		rows = append(rows, iconRow{icon: iconLink, label: p.Website})
	}
	if !p.CreatedAt.IsZero() {
		rows = append(rows, iconRow{
			icon:  iconClock,
			label: fmt.Sprintf("Joined %s (%s)", p.CreatedAt.Format("Jan 2, 2006"), ageAgo(p.CreatedAt)),
		})
	}
	rows = append(rows,
		iconRow{icon: iconPeople, label: fmt.Sprintf("%s followers", formatInt(p.Followers))},
		iconRow{icon: iconRepos, label: fmt.Sprintf("%s repos", formatInt(p.RepoCount))},
	)
	return rows
}

// ageAgo returns "N years ago" (rounded down to whole years). Falls back to
// months or days for accounts under a year old. Matches
// github-profile-summary-cards' getProfileDateJoined.
func ageAgo(since time.Time) string {
	now := time.Now()
	y := now.Year() - since.Year()
	m := int(now.Month()) - int(since.Month())
	if m < 0 || (m == 0 && now.Day() < since.Day()) {
		y--
	}
	if y > 0 {
		return fmt.Sprintf("%d %s ago", y, plural(y, "year"))
	}

	months := (now.Year()-since.Year())*12 + int(now.Month()) - int(since.Month())
	if now.Day() < since.Day() {
		months--
	}
	if months > 0 {
		return fmt.Sprintf("%d %s ago", months, plural(months, "month"))
	}

	days := int(now.Sub(since).Hours() / 24)
	if days < 0 {
		days = 0
	}
	return fmt.Sprintf("%d %s ago", days, plural(days, "day"))
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}
