package base

import (
	"context"
	"errors"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

// ErrPasteStale reports a read whose original edit location no longer exists.
var ErrPasteStale = errors.New("base: clipboard read target changed")

// EditTarget binds an edit to one attachment of an editor and a directed replacement
// range. The zero target is invalid. Losing focus alone does not invalidate a target.
type EditTarget struct {
	view  *Editor
	mount scene.Target
	at    editPosition
}

// editPosition is a directed replacement range in one state of a document.
type editPosition struct {
	lifetime       *byte
	revision       uint64
	anchor, cursor text.Position
}

// Paste binds the read to this editor's document, caret, replacement range and attachment.
// Changing focus alone leaves that receiver intact. A successful read against a
// different document revision, caret, replacement range or attachment reports
// ErrPasteStale. Read failures are reported unchanged without inspecting the target.
// A never-mounted editor may complete only if it has not entered a scene lifetime;
// detached editors refuse.
// complete runs on this UI owner with success or failure. Caller cancellation or the
// clipboard provider's owner ending revokes it; completion is not promised afterward.
// A returned error means no read was accepted. complete must not be nil.
func (e *Editor) Paste(ctx context.Context, complete func(error)) error {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.endTyping()
	if complete == nil {
		return errors.New("base: paste requires a completion receiver")
	}
	if err := ctx.Err(); err != nil {
		return context.Cause(ctx)
	}
	if e.clipboard == nil {
		return errors.ErrUnsupported
	}
	if removed(e.element) {
		return scene.ErrDetached
	}
	target := e.Target()
	return e.clipboard.Read(ctx, func(value string, err error) {
		if ctx.Err() != nil {
			return
		}
		if err == nil && !target.Current(e) {
			err = ErrPasteStale
		}
		if err == nil && value != "" {
			e.Insert(value)
		}
		complete(err)
	})
}

// Target captures the current recipient.
func (e *Editor) Target() EditTarget {
	return EditTarget{view: e, mount: e.element.Target(), at: e.position()}
}

// position is where the next edit happens. Changing sides of a wrap leaves the
// replacement bytes and the direction of the selection unchanged.
func (e *Editor) position() editPosition {
	at := editPosition{lifetime: e.editLifetime, revision: e.Revision(), cursor: e.caret, anchor: e.caret}
	if e.selection != editorSelectionNone {
		at.anchor = e.anchor
	}
	at.anchor.Affinity, at.cursor.Affinity = text.Forward, text.Forward
	return at
}

// Current checks the document, position and attachment on the UI owner.
func (p EditTarget) Current(e *Editor) bool {
	if p.view == nil || p.view != e || p != e.Target() {
		return false
	}
	if p.mount.IsZero() {
		return !e.element.HasBeenAttached()
	}
	return p.mount.Valid()
}

// ClipboardError belongs to the latest keyboard copy, cut or paste; an older
// paste completion cannot replace it. Programmatic requests return their own
// errors without changing this feedback.
func (e *Editor) ClipboardError() error { return e.clipboardFeedback.err }

func (e *Editor) pasteFromInput() {
	turn := e.clipboardFeedback.begin()
	e.finishClipboardFeedback(turn, nil)
	if err := e.Paste(context.Background(), func(err error) {
		if err != ErrPasteStale { //nolint:errorlint // Only a bare stale result is quiet; wrapped and joined provider failures must survive.
			e.finishClipboardFeedback(turn, err)
		}
	}); err != nil {
		e.finishClipboardFeedback(turn, err)
	}
}

// transfer runs a keyboard copy or cut, which settles at once. Either publishes what
// it changes in the text itself.
func (e *Editor) transfer(run func() error) {
	e.clipboardFeedback.run(e.element, func() (scene.ActionState, error) { return scene.Unchanged, run() })
}

func (e *Editor) finishClipboardFeedback(turn *byte, err error) {
	e.session.requireMutable()
	if e.clipboardFeedback.finish(turn, err) {
		e.element.Invalidate()
	}
}

// Clipboard supplies the user-facing copy and read capability.
//
// A runtime adapter commonly provides it, but the interface is declared here where
// it is consumed. A caller with somewhere else to put text is equally valid.
type Clipboard interface {
	// Copy puts text where a paste would find it. A returned error means nothing was
	// put there.
	Copy(text string) error
	// Read accepts a directed read. receive runs on the caller's UI owner sequence,
	// including for failure; it must never be invoked by a background worker.
	// Caller cancellation or this provider's owner ending revokes receive; no
	// callback is promised afterward. A returned error means no read was accepted.
	Read(ctx context.Context, receive func(string, error)) error
}
