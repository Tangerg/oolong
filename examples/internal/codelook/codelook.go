// Package codelook chooses a color scheme that suits the background of the terminal.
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
