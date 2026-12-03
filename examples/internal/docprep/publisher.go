package docprep

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/publication"
)

type preparedPublisher struct {
	base.TranscriptPublisher
	queue *Queue
}

// Publisher pins the immutable layout for the active viewport before capture.
// The transcript subscribes directly to transport capacity. Its layout request
// retries publication when that transcript's own content becomes ready.
func (q *Queue) Publisher(source base.TranscriptPublisher) base.TranscriptPublisher {
	if source == nil {
		return nil
	}
	return preparedPublisher{TranscriptPublisher: source, queue: q}
}

func (p preparedPublisher) TryPublish(body grid.Drawable) (publication.Receipt, error) {
	if p.queue.closed {
		return publication.Receipt{}, program.ErrScopeClosed
	}
	width, _ := p.queue.runtime.Size()
	if width == 0 {
		return publication.Receipt{}, program.ErrStopped
	}
	layout, ready := content.PreparedLayout(body, width)
	if !ready {
		return publication.Receipt{}, publication.ErrCapacity
	}
	return p.TranscriptPublisher.TryPublish(layout)
}
