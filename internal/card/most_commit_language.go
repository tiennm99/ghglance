package card

import (
	"github.com/tiennm99/ghglance/internal/github"
	"github.com/tiennm99/ghglance/internal/theme"
)

type mostCommitLanguageCard struct{}

func (mostCommitLanguageCard) Filename() string { return "most-commit-language.svg" }

func (mostCommitLanguageCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	return renderDonutCard("Top Languages by Commits (last year)", p.CommitsByLanguage, t), nil
}
