package card

import (
	"strings"
	"time"

	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
)

type profileCard struct{}

func (profileCard) Filename() string { return "profile-details.svg" }

// SVG renders the display name as the title and the login as its note, the
// account age, repo and follower counts as headline numbers, and one Octicon
// row per profile field the user filled in.
func (profileCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	var b strings.Builder
	title, note := cardTitle(p)
	b.WriteString(header(t, title, note))
	heroes := buildProfileHeroes(p)
	writeHeroes(&b, heroes, heroYTop, t)
	rows := buildProfileRows(p)
	hasDetail := false
	for _, h := range heroes {
		hasDetail = hasDetail || h.detail != ""
	}
	writeIconRows(&b, rows, profileRowsY0(len(rows), hasDetail), t)
	b.WriteString(footer)
	return []byte(b.String()), nil
}

// profileRowsY0 centres n icon rows (at most 4) under the headline numbers.
// Four rows leave little room, so they start lower when a number has a detail
// line, which would otherwise touch a long first row.
func profileRowsY0(n int, hasDetail bool) int {
	if n == 4 && hasDetail {
		return 130
	}
	return 124 + (4-n)*rowDY/2
}

// cardTitle is the display name with "@login" as the note, or the login
// alone when the profile has no name.
func cardTitle(p *github.Profile) (title, note string) {
	if p.Name == "" {
		return p.Login, ""
	}
	return p.Name, "@" + p.Login
}

// buildProfileHeroes puts the account age first and the followers last: age
// and repos speak for any account, a follower count only for some. An unknown
// creation date drops the age column.
func buildProfileHeroes(p *github.Profile) []hero {
	var cols []hero
	if !p.CreatedAt.IsZero() {
		n, unit := accountAge(p.CreatedAt)
		cols = append(cols, countHero(n, plural(n, unit)))
	}
	return append(cols, countHero(p.RepoCount, plural(p.RepoCount, "Repo")), countHero(p.Followers, plural(p.Followers, "Follower")))
}

// countHero prints the exact figure underneath when the headline number had
// to be compacted, so no precision is lost.
func countHero(n int, label string) hero {
	h := hero{value: heroInt(n), label: label}
	if exact := formatInt(n); h.value != exact {
		h.detail = exact
	}
	return h
}

// buildProfileRows lists the filled-in profile fields, then the join date.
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
		rows = append(rows, iconRow{icon: iconClock, label: "Joined " + p.CreatedAt.Format("Jan 2, 2006")})
	}
	return rows
}

// accountAge returns the time since the given date in whole years, or in
// months or days for accounts younger than one of the larger unit. The unit
// is singular and capitalised ("Year"). Matches github-profile-summary-cards'
// getProfileDateJoined.
func accountAge(since time.Time) (n int, unit string) {
	now := time.Now()
	months := (now.Year()-since.Year())*12 + int(now.Month()) - int(since.Month())
	if now.Day() < since.Day() {
		months--
	}
	if months >= 12 {
		return months / 12, "Year"
	}
	if months > 0 {
		return months, "Month"
	}
	return max(0, int(now.Sub(since).Hours()/24)), "Day"
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}
