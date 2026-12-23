package base

import "github.com/Tangerg/oolong/ui/core/text"

// Nested commands publish only after cursor, selection and scroll agree. Document
// commits reset this baseline after mapping every shared view, before observers run.
type editorViewUpdates struct {
	depth  int
	before editorViewState
}

type editorViewState struct {
	cursor, anchor text.Position
	selection      editorSelection
	scroll         *scrollIntent
}

func (e *Editor) viewState() editorViewState {
	return editorViewState{
		cursor: e.caret, anchor: e.anchor,
		selection: e.selection,
		scroll:    e.scroll.intent,
	}
}

func (e *Editor) beginViewUpdate() {
	e.session.requireMutable()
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
	// Its followers hear of the change even if waking the scene is interrupted.
	defer e.followers.wake(nil)
	e.element.Invalidate()
}

func (e *Editor) requireMutable() {
	requireMutable(e.element)
	e.followers.requireMutable()
}

func (e *Editor) replacementRange() (text.Position, text.Position) {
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

func (e *Editor) finishReplacement(at text.Position, changed bool) {
	e.restoreCaret(e.session.normalizeCaret(at, text.Forward))
	if !changed {
		e.revealCursor()
	}
}

func (e *Editor) restoreCaret(at text.Position) {
	e.caret = at
	e.desiredColumn = editorColumn{}
	e.selection = editorSelectionNone
}

func (e *Editor) documentChanged(previous editPatch, change ChangeMap, initiator bool) {
	doc := e.session
	first := previous.start.line
	if e.layout != nil {
		lines := doc.lines[first : first+previous.count]
		e.layout.ReplaceLines(first, len(previous.lines), editorLines(lines), change.After)
	}
	if !initiator {
		remap := func(at text.Position, snap text.Affinity) text.Position {
			// Positions outside the run retain their line-local coordinates.
			line := at.Line - first
			if line < 0 {
				return at
			}
			if line >= len(previous.lines) {
				at.Line += previous.count - len(previous.lines)
				return at
			}
			inside := offsetInLines(previous.lines, text.Position{Line: line, Byte: at.Byte})
			next := doc.caretAt(change.Position(previous.start.offset + inside))
			next.Affinity = at.Affinity
			return doc.normalizeCaret(next, snap)
		}
		e.caret = remap(e.caret, text.Forward)
		if e.selection != editorSelectionNone {
			e.anchor = remap(e.anchor, text.Backward)
		}
		e.endTyping()
	}
	e.desiredColumn = editorColumn{}
	// A peer's edit moves this view's caret but not its reader. A reveal this view
	// still owes its cursor finds the caret at its new place.
	if initiator {
		e.revealCursor()
	}
}

func (e *Editor) policyChanged() {
	e.endTyping()
	e.layout = nil
	e.revealCursor()
}
