package card

import (
	"github.com/tiennm99/ghglance/v4/internal/github"
	"github.com/tiennm99/ghglance/v4/internal/theme"
)

type mostCommitLanguageCard struct{}

func (mostCommitLanguageCard) Filename() string { return "most-commit-language.svg" }

func (mostCommitLanguageCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	return renderDonutCard("Languages by Commits", "last year", p.CommitsByLanguage, commitCountHole(p.CommitsWithLanguage), t), nil
}

// commitCountHole is the number of commits the percentages are shares of.
func commitCountHole(n int) donutHole {
	if n <= 0 {
		return donutHole{}
	}
	return donutHole{value: compactInt(n), unit: plural(n, "commit")}
}
