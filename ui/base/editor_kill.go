package base

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/text"
)

const editorKillRingLimit = 16

// editorKillRing is ordered newest first.
type editorKillRing struct {
	entries []editorKill
}

func (r *editorKillRing) add(killed EditContent, side killSide, join bool) {
	if killed.value == "" {
		return
	}
	if join && len(r.entries) > 0 {
		r.entries[0].join(killed, side)
		return
	}

	if len(r.entries) < editorKillRingLimit {
		r.entries = append(r.entries, editorKill{})
	}
	copy(r.entries[1:], r.entries[:len(r.entries)-1])
	r.entries[0] = newEditorKill(killed)
}

func (r *editorKillRing) newest() (EditContent, bool) {
	if len(r.entries) == 0 {
		return EditContent{}, false
	}
	return r.entries[0].materialize(), true
}

func (r *editorKillRing) older(at int) (killed EditContent, next int, ok bool) {
	if len(r.entries) < 2 || at < 0 || at >= len(r.entries) {
		return EditContent{}, 0, false
	}
	next = (at + 1) % len(r.entries)
	return r.entries[next].materialize(), next, true
}

// killSide is the side of the cursor that a kill takes. A kill that continues the one before
// it is joined on that side.
type killSide uint8

const (
	killBefore killSide = iota
	killAfter
)

// editorKill keeps the pieces of consecutive kills and joins them at the first yank, so
// that holding the key does not copy the whole text every time. before is in order of
// arrival and is read backwards.
type editorKill struct {
	value  EditContent
	before []EditContent
	after  []EditContent
	bytes  int
}

func newEditorKill(killed EditContent) editorKill {
	killed.value = strings.Clone(killed.value)
	return editorKill{value: killed, bytes: len(killed.value)}
}

func (k *editorKill) join(killed EditContent, side killSide) {
	killed.value = strings.Clone(killed.value)
	if side == killBefore {
		k.before = append(k.before, killed)
	} else {
		k.after = append(k.after, killed)
	}
	k.bytes += len(killed.value)
}

// materialize joins the pieces and releases them.
func (k *editorKill) materialize() EditContent {
	if len(k.before) == 0 && len(k.after) == 0 {
		return k.value
	}
	var out strings.Builder
	out.Grow(k.bytes)
	var joined EditContent
	appendPart := func(part EditContent) {
		for _, m := range part.marks {
			m.Start += out.Len()
			m.End += out.Len()
			joined.marks = append(joined.marks, m)
		}
		out.WriteString(part.value)
	}
	for _, piece := range slices.Backward(k.before) {
		appendPart(piece)
	}
	appendPart(k.value)
	for _, piece := range k.after {
		appendPart(piece)
	}
	joined.value = out.String()
	k.value = joined
	clear(k.before)
	clear(k.after)
	k.before = nil
	k.after = nil
	return k.value
}

// editorContinuation is what the next command may continue: a kill that the next kill
// joins, or a yank that YankPop replaces.
type editorContinuation struct {
	kind editorContinuationKind
	// yank is set only for a yank.
	yank editorYank
}

type editorContinuationKind uint8

const (
	editorContinuationNone editorContinuationKind = iota
	editorContinuationKill
	editorContinuationYank
)

type editorYank struct {
	start, end text.Position
	ring       int
}

// KillToEnd cuts from the cursor to the end of the line into the kill ring. At the end of
// a line it cuts the line break.
func (e *Editor) KillToEnd() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	start := e.caret
	end := text.Position{Line: e.caret.Line, Byte: len(e.session.lines[e.caret.Line])}
	if start.Compare(end) == 0 && end.Line+1 < len(e.session.lines) {
		end = text.Position{Line: end.Line + 1}
	}
	e.killRange(start, end, killAfter)
}

// KillToStart cuts from the start of the line to the cursor into the kill ring.
func (e *Editor) KillToStart() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.killRange(text.Position{Line: e.caret.Line}, e.caret, killBefore)
}

func (e *Editor) killRange(start, end text.Position, side killSide) {
	join := e.continuation.kind == editorContinuationKill
	if start.Compare(end) == 0 {
		e.endTyping()
		return
	}
	s := e.session
	killed := EditContent{value: s.textBetween(start, end)}
	if len(s.marks) != 0 {
		killed = s.Capture(s.offsetOf(start), s.offsetOf(end))
	}
	e.session.replace(e, editReplacement{start: start, end: end}, func(at text.Position, changed bool) {
		e.rememberKill(killed, side, join)
		e.finishReplacement(at, changed)
	})
}

// Yank inserts the last killed text.
func (e *Editor) Yank() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	killed, ok := e.kills.newest()
	if !ok {
		e.endTyping()
		return
	}
	start, end := e.replacementRange()
	e.applyYank(start, end, killed, 0)
}

// YankPop replaces the text of a yank just made with the next older kill. After any other
// command it does nothing.
func (e *Editor) YankPop() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	previous := e.continuation
	if previous.kind != editorContinuationYank {
		e.endTyping()
		return
	}
	killed, next, ok := e.kills.older(previous.yank.ring)
	if !ok {
		e.endTyping()
		return
	}
	e.applyYank(previous.yank.start, previous.yank.end, killed, next)
}

func (e *Editor) applyYank(start, end text.Position, killed EditContent, ring int) {
	s := e.session
	// Every insertion gets new IDs, because an earlier yank may still be in the text.
	marks := slices.Clone(killed.marks)
	offset := s.offsetOf(start)
	for i, m := range marks {
		marks[i].Kind.ElementID = s.newElementID(m.Kind.kind, m.Kind.value)
		marks[i].Start += offset
		marks[i].End += offset
	}
	s.replace(e, editReplacement{start: start, end: end, text: s.restoredText(killed), marks: marks}, func(at text.Position, changed bool) {
		e.finishReplacement(at, changed)
		e.continuation = editorContinuation{kind: editorContinuationYank, yank: editorYank{start: start, end: at, ring: ring}}
	})
}

func (e *Editor) breakContinuation() {
	e.continuation = editorContinuation{}
}

func (e *Editor) rememberKill(killed EditContent, side killSide, join bool) {
	e.kills.add(killed, side, join)
	e.continuation = editorContinuation{kind: editorContinuationKill}
}
