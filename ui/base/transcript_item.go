package base

import (
	"errors"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/internal/enum"
	"github.com/Tangerg/oolong/ui/internal/known"
)

// ContentState describes a transcript reference, independently of source and writer progress.
type ContentState uint8

// Content reference states distinguish revision, retention and irreversible responsibility transfer.
const (
	ContentLive ContentState = iota
	ContentRetained
	ContentRetired
)

var contentStateNames = [...]string{ContentLive: "live", ContentRetained: "retained", ContentRetired: "retired"}

func (s ContentState) String() string { return enum.Name(contentStateNames[:], s, "ContentState") }

// TranscriptItem is a read-only receipt for a content reference. Retirement clears
// its document and body while preserving identity and the publication receipt.
// Retaining this handle never retains the completed document's source bytes.
type TranscriptItem struct {
	id       BlockID
	observed content.Revision // last preparation announced to the selection owner
	// source is the one place an item's content comes from; nil means retired.
	source  itemSource
	cancel  func()
	receipt known.Value[publication.Receipt]
	err     error // last admission response while retained, final Err after retirement
}

// itemSource is a live stream document, which can still revise, or passive
// content whose owner may explicitly defer completion.
type itemSource interface {
	Current() content.DocumentChange
}

// A passive block’s revision advances only
// when the transcript's owner replaces it, which is how a selection over the old text
// learns that the text it named is gone.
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

// ID survives retirement without keeping the document or body alive.
func (i *TranscriptItem) ID() BlockID {
	return i.id
}

// Body returns the current drawable, or nil before preparation, after
// retirement or for a nil item. A layout holds its own width-specific projection.
func (i *TranscriptItem) Body() grid.Drawable {
	if i == nil || i.source == nil {
		return nil
	}
	return i.content().Body
}

// State reports whether this reference can still revise or participate in the live transcript.
func (i *TranscriptItem) State() ContentState {
	if i.source == nil {
		return ContentRetired
	}
	if i.content().State.Settled() {
		return ContentRetained
	}
	return ContentLive
}

// Receipt reports permanent-output progress once the publisher has admitted this
// item, and false before admission or for an item retired without publication.
func (i *TranscriptItem) Receipt() (publication.Receipt, bool) {
	return i.receipt.Get()
}

// Err preserves source, preparation and publication refusal causes while content remains readable.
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
