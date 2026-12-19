package base

import (
	"slices"
	"weak"

	"github.com/Tangerg/oolong/ui/core/text"
)

const maxUndo = 200

// Replaying the initiating view restores its caret; peers use change instead.
// Marks preserve identities that plain text cannot reconstruct.
type editSnapshot struct {
	view   weak.Pointer[Editor]
	change ChangeMap
	patch  editPatch
	caret  text.Position
}

// A discarded snapshot must release its text and marks even when the stack keeps
// spare capacity. Weak view references prevent undo from extending a view's lifetime.
type editHistory struct {
	undo, redo []editSnapshot
	typist     weak.Pointer[Editor]
}

func (s *EditSession) forgetHistory() {
	s.history = editHistory{}
}

// A typing run has one undo snapshot even though every keystroke publishes a
// change. Retain the combined replaced interval, not an ever-growing edit log.
func (h *editHistory) extend(change ChangeMap) {
	span := &h.undo[len(h.undo)-1].change
	oldEnd := span.OldEnd + max(0, change.OldEnd-span.NewEnd)
	newEnd := change.NewEnd + max(0, span.NewEnd-change.OldEnd)
	span.Start = min(span.Start, change.Start)
	span.OldEnd, span.NewEnd = oldEnd, newEnd
}

func (c ChangeMap) inverse() ChangeMap {
	return ChangeMap{Start: c.Start, OldEnd: c.NewEnd, NewEnd: c.OldEnd}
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

// travel ends typing even when the requested stack is empty. Moving its top
// snapshot swaps ownership of marks with the session.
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
	current := editSnapshot{view: weak.Make(view), patch: previous, caret: view.caret, change: snapshot.change.inverse()}
	// A peer replays the document change without adopting the initiating view's caret.
	if current.view != snapshot.view {
		current.view = weak.Pointer[Editor]{}
	}
	*to = pushEditSnapshot(*to, current)

	changed := !slices.Equal(current.patch.lines, snapshot.patch.lines) || !slices.Equal(s.marks, snapshot.patch.marks)
	s.editBuffer = next
	var restored *Editor
	if snapshot.view.Value() == view {
		view.restoreCaret(snapshot.caret)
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
	// Typing and same-line backspace never add a line. After the first
	// selection replacement, the run edits only the resulting line.
	if policy == coalesceEdit && s.history.typist.Value() == view {
		s.history.extend(change)
		return
	}
	state := editSnapshot{view: weak.Make(view), patch: previous, caret: view.caret, change: change}
	s.history.undo = pushEditSnapshot(s.history.undo, state)
	s.history.redo = nil
	s.history.typist = weak.Pointer[Editor]{}
	if policy == coalesceEdit {
		s.history.typist = state.view
	}
}
