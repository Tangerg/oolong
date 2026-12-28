package base

import (
	"context"
	"errors"

	"github.com/Tangerg/oolong/ui/core/scene"
)

// ErrPasteStale reports a paste whose [EditTarget] did not last until the text arrived.
var ErrPasteStale = errors.New("base: clipboard read target changed")

// EditTarget is the cursor or selection of an editor at one moment. It is no longer
// current after an edit, a movement or a removal from the scene, even if that is undone.
// Losing the focus does not matter. The zero value is never current.
type EditTarget struct {
	view     *Editor
	mount    scene.Target
	location uint64
}

// Paste asks the clipboard for text and inserts it at the cursor or selection of this
// moment. If that [EditTarget] is no longer current when the text arrives, the result is
// [ErrPasteStale]. complete must not be nil. It gets the result on the UI goroutine, unless
// ctx is canceled or the clipboard's owner ends first. A returned error means that nothing
// was asked.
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

func (e *Editor) Target() EditTarget {
	return EditTarget{view: e, mount: e.element.Target(), location: e.location}
}

// Current reports whether e has stayed at the target.
func (t EditTarget) Current(e *Editor) bool {
	if t.view == nil || t.view != e || t != e.Target() {
		return false
	}
	if t.mount.IsZero() {
		return !e.element.HasBeenAttached()
	}
	return t.mount.Valid()
}

// ClipboardError returns the error of the last copy, cut or paste by key. [Editor.Copy],
// [Editor.Cut] and [Editor.Paste] report theirs directly.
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

func (e *Editor) transfer(run func() error) {
	e.clipboardFeedback.run(e.element, func() (scene.ActionState, error) { return scene.Unchanged, run() })
}

func (e *Editor) finishClipboardFeedback(turn *requestTurn, err error) {
	e.session.requireMutable()
	if e.clipboardFeedback.finish(turn, err) {
		e.element.Invalidate()
	}
}

// Clipboard copies and reads text. The host session usually provides it.
type Clipboard interface {
	// Copy returns an error if nothing was copied.
	Copy(text string) error
	// Read asks for the text and calls receive with it or with an error. receive must run on
	// the UI goroutine, and not at all once ctx is canceled or the clipboard's owner has
	// ended. A returned error means that nothing was asked.
	Read(ctx context.Context, receive func(string, error)) error
}
