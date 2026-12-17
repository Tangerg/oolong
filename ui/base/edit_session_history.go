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
	view     weak.Pointer[Editor]
	change   ChangeMap
	lines    []string
	marks    []elementMark
	caret    Caret
	affinity text.Affinity
}

// A discarded snapshot must release its text and marks even when the stack keeps
// spare capacity. Weak view references prevent undo from extending a view's lifetime.
type editHistory struct {
	undo, redo []editSnapshot
	typist     weak.Pointer[Editor]
}

func (h *editHistory) clear() {
	*h = editHistory{}
}

func (h *editHistory) record(state editSnapshot) {
	h.typist = weak.Pointer[Editor]{}
	// The session shifts marks in place on its next edit. Published lines are immutable.
	state.marks = slices.Clone(state.marks)
	h.undo = pushEditSnapshot(h.undo, state)
	h.redo = nil
}

// A typing run has one undo snapshot even though every keystroke publishes a
// change. Retain the combined replaced interval, not an ever-growing edit log.
func (h *editHistory) extend(change ChangeMap) {
	span := &h.undo[len(h.undo)-1].change
	if span.After == 0 {
		*span = change
		return
	}
	oldEnd := span.OldEnd + max(0, change.OldEnd-span.NewEnd)
	newEnd := change.NewEnd + max(0, span.NewEnd-change.OldEnd)
	span.Start = min(span.Start, change.Start)
	span.OldEnd, span.NewEnd, span.After = oldEnd, newEnd, change.After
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

func (s *EditSession) snapshot(view *Editor) editSnapshot {
	return editSnapshot{
		view: weak.Make(view), lines: s.lines, marks: s.marks,
		caret: view.caret, affinity: view.affinity,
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
	s.requireMutable()
	view.endTyping()
	s.history.typist = weak.Pointer[Editor]{}
	last := len(*from) - 1
	snapshot := (*from)[last]
	*from = slices.Delete(*from, last, last+1)
	current := s.snapshot(view)
	// A peer replays the document change without adopting the initiating view's caret.
	if current.view != snapshot.view {
		current.view = weak.Pointer[Editor]{}
	}
	current.change = snapshot.change.inverse()
	*to = pushEditSnapshot(*to, current)

	changed := !slices.Equal(s.lines, snapshot.lines) || !slices.Equal(s.marks, snapshot.marks)
	before := s.lines
	s.lines, s.marks = snapshot.lines, snapshot.marks
	var restored *Editor
	if snapshot.view.Value() == view {
		view.restoreCaret(snapshot.caret, snapshot.affinity)
		restored = view
	}
	if changed {
		s.commit(restored, before, current.change, false)
	}
}

func (s *EditSession) forgetHistory() {
	s.requireMutable()
	s.history.clear()
}

func (s *EditSession) prepareHistory(view *Editor, policy editHistoryPolicy, changed bool) {
	if policy == discardEdits {
		s.history.clear()
		for _, peer := range s.views.Live() {
			peer.kills = editorKillRing{}
			peer.breakContinuation()
			peer.editLifetime = new(byte)
		}
		return
	}
	if !changed {
		s.history.endTyping(view)
		return
	}
	if policy == coalesceEdit && s.history.typist.Value() == view {
		return
	}
	state := s.snapshot(view)
	s.history.record(state)
	if policy == coalesceEdit {
		s.history.typist = state.view
	}
}
