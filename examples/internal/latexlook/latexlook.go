// Package latexlook has the look of formulas in the examples.
package latexlook

import (
	"github.com/Tangerg/oolong/extensions/latex"
	"github.com/Tangerg/oolong/ui/kit"
)

func New(theme kit.Theme, locale string) latex.Look {
	return latex.Look{
		Text: theme.Text, Rule: theme.Subtle, Error: theme.Danger,
		Glyphs: latex.GlyphsFor(locale),
	}
}
