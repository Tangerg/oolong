//go:build unix

package term

import (
	"image"

	"golang.org/x/sys/unix"

	"github.com/Tangerg/oolong/ui/core/input"
)

func (t *Terminal) measure() (dimensions, error) {
	size, err := unix.IoctlGetWinsize(t.outFD, unix.TIOCGWINSZ)
	if err != nil {
		return dimensions{}, err
	}
	d := dimensions{cells: input.Resize{Width: int(size.Col), Height: int(size.Row)}}
	if size.Col > 0 && size.Row > 0 {
		x, y := size.Xpixel/size.Col, size.Ypixel/size.Row
		if x > 0 && y > 0 {
			d.cellPixels = image.Pt(int(x), int(y))
		}
	}
	return d, nil
}
