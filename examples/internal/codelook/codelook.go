// Package codelook keeps code colors with the examples because the scheme is the
// application's choice; only its brightness follows the terminal's ground, since
// a dark scheme's light text is unreadable on a light terminal.
package codelook

import (
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/ui/core/grid"
)

func New(ground grid.Ground) (highlight.Renderer, error) {
	if ground.Light() {
		return highlight.New("github")
	}
	return highlight.New("github-dark")
}
