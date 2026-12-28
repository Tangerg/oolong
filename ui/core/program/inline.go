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
func (p Publisher) TryPublish(body grid.Drawable) (publication.Receipt, error) {
	owner := p.runtime.owner()
	if owner == nil {
		return publication.Receipt{}, ErrStopped
	}
	if owner.inline == nil {
		return publication.Receipt{}, errors.ErrUnsupported
	}
	if err := owner.writer.Err(); err != nil {
		// A transcript may publish from a read-only scene borrow.
		owner.inline.publisher.Written(owner.writer.Written())
		owner.failOutput(err)
		_ = owner.fail(err) // TryPublish below returns the failure to the caller.
	}
	receipt, err := owner.inline.publisher.TryPublish(body)
	if err == nil {
		p.runtime.Refresh()
	}
	return receipt, err
}

// Subscribe calls fn on the UI goroutine after progress and after a change of the capture
// width, until the returned function is called.
func (p Publisher) Subscribe(fn func()) func() {
	if owner := p.runtime.owner(); owner != nil && owner.inline != nil {
		return owner.inline.publisher.Subscribe(fn)
	}
	return func() {}
}
