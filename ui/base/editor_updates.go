package base

import "github.com/Tangerg/oolong/ui/core/text"

// Nested commands publish only after cursor, selection and scroll agree. Document
// commits reset this baseline after mapping every shared view, before observers run.
type editorViewUpdates struct {
	changes subscriptions[struct{}]
	depth   int
	before  editorViewState
}

type editorViewState struct {
	cursor, anchor Caret
	selection      editorSelection
	affinity       text.Affinity
	scrollVersion  *byte
}

func (e *Editor) viewState() editorViewState {
	return editorViewState{
		cursor: e.caret, anchor: e.anchor,
		selection: e.selection, affinity: e.affinity,
		scrollVersion: e.scroll.version,
	}
}

func (e *Editor) beginViewUpdate() {
	e.requireMutable()
	if e.updates.depth == 0 {
		e.updates.before = e.viewState()
	}
	e.updates.depth++
}

func (e *Editor) endViewUpdate() {
	e.updates.depth--
	if e.updates.depth == 0 && e.updates.before != e.viewState() {
		e.publishViewUpdate()
	}
}

func (e *Editor) publishViewUpdate() {
	e.updates.before = e.viewState()
	e.updates.changes.publish(struct{}{}, e.element.Invalidate)
}

func (e *Editor) requireMutable() {
	requireMutable(e.element)
	e.Session().requireMutable()
}

func (e *Editor) replacementRange() (Caret, Caret) {
	if start, end, selected := e.Selection(); selected {
		return start, end
	}
	caret := e.caret
	return caret, caret
}

// The session calls this only after every refusal boundary, so a rejected edit
// cannot end a typing group or lose a view's drag and yank continuation.
// prepareEdit settles interaction state before an edit. Any edit ends a pointer
// drag: the edit replaces the selection the drag was extending, and a drag left
// running would move the caret with no selection to extend.
func (e *Editor) prepareEdit() {
	e.endDrag()
	e.breakContinuation()
}

func (e *Editor) finishReplacement(at Caret, changed bool) {
	e.finishReplacementAt(at, text.Forward, changed)
}

func (e *Editor) finishReplacementAt(at Caret, affinity text.Affinity, changed bool) {
	e.restoreCaret(e.Session().normalizeCaret(at, text.Forward), affinity)
	if !changed {
		e.revealCursor()
	}
}

func (e *Editor) restoreCaret(at Caret, affinity text.Affinity) {
	e.caret, e.affinity = at, affinity
	e.desiredColumn = editorColumn{}
	e.selection = editorSelectionNone
}

func (e *Editor) documentChanged(before []string, change ChangeMap, initiator bool) {
	if !initiator {
		cursor := change.Position(offsetInLines(before, e.caret))
		anchor := change.Position(offsetInLines(before, e.anchor))
		doc := e.Session()
		e.caret = doc.normalizeCaret(doc.caretAt(cursor), text.Forward)
		e.affinity = text.Forward
		e.anchor = doc.normalizeCaret(doc.caretAt(anchor), text.Backward)
		e.endTyping()
	}
	e.desiredColumn = editorColumn{}
	// A peer's edit moves this view's caret but not its reader. Only a reveal this
	// view still owes its own cursor follows the caret to its new place; a reader
	// who scrolled away stays where they are.
	if initiator || e.scroll.revealPending(e.cursorReveal) {
		e.revealCursor()
	}
}

func (e *Editor) policyChanged() {
	e.endTyping()
	e.layout = nil
	e.revealCursor()
}
