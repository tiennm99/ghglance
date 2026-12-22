package card

import (
	"math"
	"strconv"

	"github.com/tiennm99/ghglance/v3/internal/github"
	"github.com/tiennm99/ghglance/v3/internal/theme"
)

type languagesBySizeCard struct{}

func (languagesBySizeCard) Filename() string { return "languages-by-size.svg" }

// SVG shows each language's share of the code in the user's own non-fork
// repos, by linguist byte count.
func (languagesBySizeCard) SVG(p *github.Profile, t theme.Theme) ([]byte, error) {
	return renderDonutCard("Languages by Size", "no forks", p.LanguagesBySize, codeSizeHole(p.LanguagesBySize), t), nil
}

// codeSizeHole is the summed size of every language in decimal units, with
// one decimal below 10 ("1.2") and none from there ("24"). A value that would
// round to 1000 moves to the next unit, so it never exceeds 3 characters.
func codeSizeHole(stats []github.LangStat) donutHole {
	var total int64
	for _, s := range stats {
		total += s.Value
	}
	if total <= 0 {
		return donutHole{}
	}
	if total < 1000 {
		return donutHole{value: strconv.FormatInt(total, 10), unit: "B of code"}
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v, u := float64(total)/1000, 0
	for math.Round(v) >= 1000 && u < len(units)-1 {
		v /= 1000
		u++
	}
	value := strconv.FormatFloat(v, 'f', 1, 64)
	if math.Round(v*10) >= 100 {
		value = strconv.FormatFloat(math.Round(v), 'f', 0, 64)
	}
	return donutHole{value: value, unit: units[u] + " of code"}
}
