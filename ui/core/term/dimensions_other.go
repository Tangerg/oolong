//go:build !unix

package term

import (
	xterm "golang.org/x/term"

	"github.com/Tangerg/oolong/ui/core/input"
)

func (t *Terminal) measure() (dimensions, error) {
	w, h, err := xterm.GetSize(t.outFD)
	return dimensions{cells: input.Resize{Width: w, Height: h}}, err
}
