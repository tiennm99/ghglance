package card

import (
	"github.com/tiennm99/ghglance/v2/internal/github"
	"github.com/tiennm99/ghglance/v2/internal/theme"
)

type languagesBySizeCard struct{}

func (languagesBySizeCard) Filename() string { return "languages-by-size.svg" }

// SVG shows each language's share of the code in the user's own non-fork
// repos, by linguist byte count.
func (languagesBySizeCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	return renderDonutCard("Languages by Code Size", p.LanguagesBySize, t), nil
}
