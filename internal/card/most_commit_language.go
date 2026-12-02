package card

import (
	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
)

type mostCommitLanguageCard struct{}

func (mostCommitLanguageCard) Filename() string { return "most-commit-language.svg" }

func (mostCommitLanguageCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	return renderDonutCard("Top Languages by Commits (last year)", p.CommitsByLanguage, t), nil
}
