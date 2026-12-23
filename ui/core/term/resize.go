package term

import (
	"image"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
)

// dimensions includes the cell size, because a change of font changes how images fit.
// Zero means that it is unknown.
type dimensions struct {
	cells      input.Resize
	cellPixels image.Point
}

func pollResize(stop <-chan struct{}, ticks <-chan time.Time, observe func()) {
	for {
		select {
		case _, ok := <-ticks:
			if !ok {
				return
			}
			observe()
		case <-stop:
			return
		}
	}
}

// Size returns the terminal's size in cells.
func (t *Terminal) Size() (w, h int, err error) {
	d, err := t.measure()
	return d.cells.Width, d.cells.Height, err
}

// CellSize returns the size of one cell in pixels. ok is false if the terminal does not
// report it.
func (t *Terminal) CellSize() (image.Point, bool) {
	d, err := t.measure()
	return d.cellPixels, err == nil && d.cellPixels != (image.Point{})
}

// noteResize measures under the lock, so that a late watcher cannot replace a newer
// size. force publishes a size that has not changed.
func (t *Terminal) noteResize(measure func() (dimensions, error), force bool) {
	t.resizeMu.Lock()
	defer t.resizeMu.Unlock()
	d, err := measure()
	if err != nil || !force && t.lastSize != nil && *t.lastSize == d {
		return
	}
	t.lastSize = new(d)
	t.publishResize(d.cells)
}

// publishResize replaces a size that the pump has not taken yet. It requires resizeMu.
func (t *Terminal) publishResize(latest input.Resize) {
	select {
	case t.resized <- latest:
		return
	default:
	}
	select {
	case <-t.resized:
	default:
	}
	// There is room now, because resizeMu admits one sender at a time.
	t.resized <- latest
}
