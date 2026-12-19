package term

import (
	"image"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
)

// A resize can change how an image fits without adding any rows or columns.
// Compare the two measurements from the same observation. A zero cell size
// means that pixel dimensions are unavailable.
type dimensions struct {
	cells      input.Resize
	cellPixels image.Point
}

// Polling and signal-based platforms offer the same measurement to the
// terminal, which serializes it against handover.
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

// Size is the terminal's size in cells.
func (t *Terminal) Size() (w, h int, err error) {
	d, err := t.measure()
	return d.cells.Width, d.cells.Height, err
}

// CellSize reports pixels per cell. The cell count alone cannot determine
// an aspect ratio, so both pixel dimensions must be available.
func (t *Terminal) CellSize() (image.Point, bool) {
	d, err := t.measure()
	return d.cellPixels, err == nil && d.cellPixels != (image.Point{})
}

// Measure under the same lock as publication: a delayed watcher must not
// overwrite a newer handover measurement. Handover forces a repaint even
// when the child returned the same size, because the display may have changed.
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

// publishResize offers the newest measured size to the input pump. Dimensions are
// replaceable state: when the pump has not consumed an older observation, replace it
// instead of dropping the newer truth or blocking the platform watcher.
//
// The caller holds resizeMu, which is also what serializes the producers below.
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
	// Producers are serialized by resizeMu. After removing their older value the
	// mailbox has room, even if the pump raced and consumed that value first.
	t.resized <- latest
}
