package base

import (
	"slices"
	"weak"

	"github.com/Tangerg/oolong/ui/core/text"
)

const maxUndo = 200

// editSnapshot restores the cursor and selection of the view that made the edit. Other views
// map theirs through change.
type editSnapshot struct {
	view          weak.Pointer[Editor]
	change        ChangeMap
	patch         editPatch
	caret, anchor text.Position
	selected      bool
}

func snapshotEdit(view *Editor, patch editPatch, change ChangeMap) editSnapshot {
	_, _, selected := view.Selection()
	return editSnapshot{
		view: weak.Make(view), patch: patch, change: change,
		caret: view.caret, anchor: view.anchor, selected: selected,
	}
}

// editHistory refers to its views weakly, so that undo does not keep one alive.
type editHistory struct {
	undo, redo []editSnapshot
	typist     weak.Pointer[Editor]
}

func (s *EditSession) forgetHistory() {
	s.history = editHistory{}
}

// extend merges change into the last step, so that a typing run is one undo step.
func (h *editHistory) extend(change ChangeMap) {
	previous := &h.undo[len(h.undo)-1].change
	start, oldEnd, newEnd := previous.Bounds()
	nextStart, nextOld, nextNew := change.Bounds()
	*previous = singleChange(min(start, nextStart), oldEnd+max(0, nextOld-newEnd), nextNew+max(0, newEnd-nextOld))
}

func pushEditSnapshot(stack []editSnapshot, state editSnapshot) []editSnapshot {
	stack = append(stack, state)
	if len(stack) <= maxUndo {
		return stack
	}
	return slices.Delete(stack, 0, len(stack)-maxUndo)
}

func (h *editHistory) endTyping(view *Editor) {
	if h.typist.Value() == view {
		h.typist = weak.Pointer[Editor]{}
	}
}

func (s *EditSession) undo(view *Editor) { s.travel(view, &s.history.undo, &s.history.redo) }

func (s *EditSession) redo(view *Editor) { s.travel(view, &s.history.redo, &s.history.undo) }

// travel ends a typing run even if there is nothing to undo.
func (s *EditSession) travel(view *Editor, from, to *[]editSnapshot) {
	if len(*from) == 0 {
		view.endTyping()
		return
	}
	view.endTyping()
	s.history.typist = weak.Pointer[Editor]{}
	last := len(*from) - 1
	snapshot := (*from)[last]
	*from = slices.Delete(*from, last, last+1)
	next, previous := snapshot.patch.exchange(s.editBuffer, false)
	current := snapshotEdit(view, previous, snapshot.change.inverse())
	// Another view keeps its own cursor.
	if current.view != snapshot.view {
		current.view = weak.Pointer[Editor]{}
	}
	*to = pushEditSnapshot(*to, current)

	changed := !slices.Equal(current.patch.lines, snapshot.patch.lines) || !slices.Equal(s.marks, snapshot.patch.marks)
	s.editBuffer = next
	var restored *Editor
	if snapshot.view.Value() == view {
		view.restoreCaret(snapshot.caret)
		if snapshot.selected {
			view.anchor, view.selection = snapshot.anchor, editorSelecting
		}
		restored = view
	}
	if changed {
		s.commit(restored, previous, current.change)
	}
}

func (s *EditSession) prepareHistory(view *Editor, policy editHistoryPolicy, previous editPatch, change ChangeMap) {
	if policy == discardEdits {
		s.forgetHistory()
		for peer := range s.views.All() {
			peer.kills = editorKillRing{}
			peer.breakContinuation()
			peer.editLifetime = new(byte)
		}
		return
	}
	if previous.lines == nil {
		s.history.endTyping(view)
		return
	}
	// Within a run, typing and deleting stay on one line once the selection is replaced.
	if policy == coalesceEdit && s.history.typist.Value() == view {
		s.history.extend(change)
		return
	}
	state := snapshotEdit(view, previous, change)
	s.history.undo = pushEditSnapshot(s.history.undo, state)
	s.history.redo = nil
	s.history.typist = weak.Pointer[Editor]{}
	if policy == coalesceEdit {
		s.history.typist = state.view
	}
}
