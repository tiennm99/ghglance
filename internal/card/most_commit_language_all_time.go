package card

import (
	"github.com/tiennm99/ghglance/internal/github"
	"github.com/tiennm99/ghglance/internal/theme"
)

type mostCommitLanguageAllTimeCard struct{}

func (mostCommitLanguageAllTimeCard) Filename() string {
	return "most-commit-language-all-time.svg"
}

func (mostCommitLanguageAllTimeCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	return renderDonutCard("Top Languages by Commits (all time)", p.CommitsByLanguageAllTime, t), nil
}
