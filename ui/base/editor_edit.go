package base

import "github.com/Tangerg/oolong/ui/core/text"

// Insert inserts text at the cursor as one undo step, splitting lines at newlines.
func (e *Editor) Insert(s string) { e.insert(s, false) }

func (e *Editor) insert(value string, typed bool) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	if value == "" {
		// A handled no-op ends the interaction however the key was encoded.
		e.endTyping()
		return
	}
	e.ensure()
	start, end := e.replacementRange()
	history := recordEdit
	if typed {
		history = coalesceEdit
	}
	e.Session().replace(e, editReplacement{start: start, end: end, text: value, history: history}, e.finishReplacement)
}

// Replace swaps the byte range [start, end) of line for value, and leaves the
// cursor after what was put in. The line is clamped to the document, and the range
// to the line, expanded to whole grapheme clusters; a terminal cursor cannot
// address half of one. The line is explicit, as a [Token] carries it: a range read
// from one line must never edit whichever line the cursor has since moved to.
//
// It is one edit rather than a delete and an insert so that it is one step to undo:
// accepting a completion is one thing the user did, and taking it back should not
// take two. A token never spans lines, which is why the range does not either.
func (e *Editor) Replace(line, start, end int, value string) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	from, to := e.lineRange(line, start, end)
	e.Session().replace(e, editReplacement{start: from, end: to, text: value}, e.finishReplacement)
}

func (e *Editor) lineRange(line, start, end int) (Caret, Caret) {
	e.ensure()
	session := e.Session()
	line = min(max(line, 0), len(session.lines)-1)
	source := session.lines[line]
	from := Caret{Line: line, Byte: clusterPosition(source, start, text.Backward)}
	to := from
	if end > start {
		to.Byte = clusterPosition(source, end, text.Forward)
	}
	return from, to
}

func (e *Editor) InsertRune(r rune) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	// InsertRune cannot create logical lines; Printable preserves tabs but not line breaks.
	e.insert(text.Printable(string(r)), true)
}

// Newline splits the line at the cursor, and does nothing at all in a field that holds
// one line.
func (e *Editor) Newline() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	if e.oneLine() {
		e.endTyping()
		return
	}
	e.Insert("\n")
}

// DeleteBack removes the cluster before the cursor, or joins this line to the one
// above when the cursor is at the start of a line.
func (e *Editor) DeleteBack() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.ensure()
	start := e.Session().stepCaret(e.caret, text.Backward, text.PrevCluster)
	if start == e.caret {
		e.endTyping()
		return
	}
	history := recordEdit
	if start.Line == e.caret.Line {
		history = coalesceEdit
	}
	e.Session().replace(e, editReplacement{start: start, end: e.caret, history: history}, e.finishReplacement)
}

// DeleteForward removes the cluster after the cursor, or joins the line below.
func (e *Editor) DeleteForward() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.ensure()
	end := e.Session().stepCaret(e.caret, text.Forward, nextClusterBoundary)
	if end == e.caret {
		e.endTyping()
		return
	}
	e.Session().replace(e, editReplacement{start: e.caret, end: end}, e.finishReplacement)
}

func (e *Editor) DeleteWordBack() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.ensure()
	start := e.Session().stepCaret(e.caret, text.Backward, wordStart)
	e.killRange(start, e.caret, true)
}

func (e *Editor) Undo() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.Session().undo(e)
}

func (e *Editor) Redo() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.Session().redo(e)
}

// InsertElement inserts an atomic text unit and returns it. Line breaks become spaces
// so its line-local range remains valid. An ordinary separator follows; a leading
// separator prevents joining the preceding grapheme. Empty bodies insert nothing.
func (e *Editor) InsertElement(kind ElementKind, body string) Element {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.ensure()
	start, end := e.replacementRange()
	return e.Session().insertElement(e, start, end, kind, body, e.finishReplacement)
}

// ReplaceElement uses the range rules of [Editor.Replace] and the separator
// rules of [Editor.InsertElement]. It replaces the range in a single undo
// step without first moving the cursor or changing the selection.
func (e *Editor) ReplaceElement(line, start, end int, kind ElementKind, body string) Element {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	from, to := e.lineRange(line, start, end)
	return e.Session().insertElement(e, from, to, kind, body, e.finishReplacement)
}

// Elements is every element in the text, in the order they appear. The slice is a
// copy: a caller cannot move an element by writing to it.
func (e *Editor) Elements() []Element {
	out := make([]Element, 0, len(e.Session().marks))
	for _, m := range e.Session().marks {
		out = append(out, e.Session().elementOf(m))
	}
	return out
}

// ElementAt is the element covering a position, and whether there is one. The end is
// exclusive, so the position just after an element is outside it. Out-of-range
// positions return false.
func (e *Editor) ElementAt(at Caret) (Element, bool) {
	lines := e.Session().lines
	if at.Line < 0 || at.Line >= len(lines) || at.Byte < 0 || at.Byte >= len(lines[at.Line]) {
		return Element{}, false
	}
	offset := offsetInLines(lines, at)
	for _, m := range e.Session().marks {
		if m.Covers(offset) {
			return e.Session().elementOf(m), true
		}
	}
	return Element{}, false
}

// RemoveElement deletes an element's text and forgets it, reporting whether it was
// there to remove.
func (e *Editor) RemoveElement(id ElementID) bool {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	start, end, found := e.Session().elementRemoval(id)
	if !found {
		return false
	}
	e.Session().replace(e, editReplacement{start: start, end: end}, e.finishReplacement)
	return true
}

// RetainedElementIDs returns identities reachable from the document or undo/redo
// history. Applications may release associated payloads only after they disappear
// from this set. The returned slice is owned by the caller.
func (e *Editor) RetainedElementIDs() []ElementID {
	return e.Session().retainedElementIDs()
}

// ForgetHistory ends the lifetime of edits no longer available to Undo or Redo.
// Current document elements remain live.
func (e *Editor) ForgetHistory() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.endTyping()
	e.Session().forgetHistory()
}
