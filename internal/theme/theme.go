// Package theme defines SVG color palettes used by card renderers: Dracula and
// Alucard, its light variant, as published at https://draculatheme.com/spec.
package theme

import "sort"

// Theme describes the colors applied to a rendered card.
type Theme struct {
	ID            string
	Title         string  // card title
	Text          string  // every word and number that is not a headline
	Background    string  // card fill
	Stroke        string  // card outline
	StrokeOpacity float64 // 0-1; 0 hides the outline
	Muted         string  // axes, icons, empty slots
	Accent        string  // charts and headline numbers, the main color
	Highlight     string  // the one mark a chart points out
}

var themes = map[string]Theme{
	"dracula": {
		Title:         "#ff79c6", // Pink
		Text:          "#f8f8f2", // Foreground
		Background:    "#282a36", // Background
		Stroke:        "#44475a", // Selection
		StrokeOpacity: 1,
		Muted:         "#6272a4", // Comment
		Accent:        "#bd93f9", // Purple
		Highlight:     "#ff79c6", // Pink
	},
	"alucard": {
		Title:         "#a3144d", // Pink
		Text:          "#1f1f1f", // Foreground
		Background:    "#fffbeb", // Background
		Stroke:        "#cfcfde", // Selection
		StrokeOpacity: 1,
		Muted:         "#6c664b", // Comment
		Accent:        "#644ac9", // Purple
		Highlight:     "#a3144d", // Pink
	},
}

func init() {
	// Populate ID fields from the map key so callers can read theme.ID.
	for id, t := range themes {
		t.ID = id
		themes[id] = t
	}
}

// Lookup returns the theme with the given id.
func Lookup(id string) (Theme, bool) {
	t, ok := themes[id]
	return t, ok
}

// IDs returns every registered theme id sorted alphabetically.
func IDs() []string {
	out := make([]string, 0, len(themes))
	for id := range themes {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}
