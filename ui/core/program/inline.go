package program

import (
	"errors"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
)

// InlineRuntime can also publish permanent content.
type InlineRuntime struct{ *Runtime }

func (r *InlineRuntime) Publisher() Publisher { return Publisher{runtime: r.Runtime} }

// Publisher puts finished content above the live block. The zero value is stopped, as is
// any Publisher after its session ended.
type Publisher struct{ runtime *Runtime }

// TryPublish captures body and schedules its frame. Once the session has stopped or the
// writer has failed, it fails without measuring or drawing.
func (publisher Publisher) TryPublish(body grid.Drawable) (publication.Receipt, error) {
	p := publisher.runtime.owner()
	if p == nil {
		return publication.Receipt{}, ErrStopped
	}
	if p.inline == nil {
		return publication.Receipt{}, errors.ErrUnsupported
	}
	if err := p.writer.Err(); err != nil {
		// A transcript may publish from a read-only scene borrow.
		p.inline.publisher.Written(p.writer.Written())
		p.failOutput(err)
		_ = p.fail(err)
	}
	receipt, err := p.inline.publisher.TryPublish(body)
	if err == nil {
		publisher.runtime.Refresh()
	}
	return receipt, err
}

// Subscribe calls fn on the UI goroutine after progress and after a change of the capture
// width, until the returned function is called.
func (publisher Publisher) Subscribe(fn func()) func() {
	if p := publisher.runtime.owner(); p != nil && p.inline != nil {
		return p.inline.publisher.Subscribe(fn)
	}
	return func() {}
}
