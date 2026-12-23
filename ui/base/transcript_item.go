package base

import (
	"errors"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/internal/enum"
	"github.com/Tangerg/oolong/ui/internal/known"
)

// ContentState is the stage of an item in its [Transcript].
type ContentState uint8

// A live item can still change, a retained one is complete, and a retired one has left the
// transcript.
const (
	ContentLive ContentState = iota
	ContentRetained
	ContentRetired
)

var contentStateNames = [...]string{ContentLive: "live", ContentRetained: "retained", ContentRetired: "retired"}

func (s ContentState) String() string { return enum.Name(contentStateNames[:], s, "ContentState") }

// TranscriptItem refers to one item of a [Transcript]. Once the item is retired, this keeps
// the ID, the receipt and the last error, but not the content.
type TranscriptItem struct {
	id       BlockID
	observed content.Revision // the revision that the selection was last told about
	// source is nil after retirement.
	source  itemSource
	cancel  func()
	receipt known.Value[publication.Receipt]
	err     error // the last answer of the publisher, or the final Err after retirement
}

// itemSource is a [content.StreamDocument] or a [passiveContent].
type itemSource interface {
	Current() content.DocumentChange
}

// passiveContent gets a new revision only when its body is replaced, which ends a selection
// in the old text.
type passiveContent struct {
	body     grid.Drawable
	pending  bool
	revision content.Revision
}

func (p passiveContent) Current() content.DocumentChange {
	state := content.Final
	if p.pending {
		state = content.Receiving
	}
	return content.DocumentChange{Body: p.body, BodyRevision: p.revision, State: state}
}

func (i *TranscriptItem) ID() BlockID {
	return i.id
}

// Body returns nil before the content is prepared, after retirement and for a nil item.
func (i *TranscriptItem) Body() grid.Drawable {
	if i == nil || i.source == nil {
		return nil
	}
	return i.content().Body
}

func (i *TranscriptItem) State() ContentState {
	if i.source == nil {
		return ContentRetired
	}
	if i.content().State.Settled() {
		return ContentRetained
	}
	return ContentLive
}

// Receipt returns false until the publisher has accepted the item, and for an item retired
// without publication.
func (i *TranscriptItem) Receipt() (publication.Receipt, bool) {
	return i.receipt.Get()
}

// Err returns the error of the content and the refusal of the publisher. Waiting for
// capacity or for a layout is not an error.
func (i *TranscriptItem) Err() error {
	if i.source == nil {
		return i.err
	}
	err, refusal := i.content().Err(), i.refusal()
	if refusal == nil {
		return err
	}
	if err == nil {
		return refusal
	}
	return errors.Join(err, refusal)
}

func (i *TranscriptItem) refusal() error {
	switch i.err {
	case publication.ErrCapacity, publication.ErrLayoutNotReady: //nolint:errorlint // A wrapped wait can also carry a terminal failure.
		return nil
	default:
		return i.err
	}
}

func (i *TranscriptItem) content() content.DocumentChange { return i.source.Current() }

func (i *TranscriptItem) retire() {
	i.err = i.Err()
	if i.cancel != nil {
		i.cancel()
		i.cancel = nil
	}
	i.source = nil
}
