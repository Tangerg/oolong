package base

import "github.com/Tangerg/oolong/ui/core/text"

// Insert inserts text at the cursor as one undo step, splitting lines at newlines.
func (e *Editor) Insert(s string) { e.insert(e.Session().canonicalText(s), recordEdit) }

func (e *Editor) insert(value string, history editHistoryPolicy) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	if value == "" {
		// A handled no-op ends the interaction however the key was encoded.
		e.endTyping()
		return
	}
	e.ensure()
	start, end := e.replacementRange()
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
	s := e.Session()
	s.replace(e, editReplacement{start: from, end: to, text: s.canonicalText(value)}, e.finishReplacement)
}

func (e *Editor) lineRange(line, start, end int) (text.Position, text.Position) {
	e.ensure()
	session := e.Session()
	line = min(max(line, 0), len(session.lines)-1)
	source := session.lines[line]
	from := text.Position{Line: line, Byte: text.NormalizeOffset(source, start, text.Backward)}
	to := from
	if end > start {
		to.Byte = text.NormalizeOffset(source, end, text.Forward)
	}
	return from, to
}

func (e *Editor) InsertRune(r rune) {
	// InsertRune cannot create logical lines; Printable preserves tabs but not line breaks.
	e.insert(text.Printable(string(r)), coalesceEdit)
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
	if start.Compare(e.caret) == 0 {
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
	if end.Compare(e.caret) == 0 {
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

// Undo restores the previous edit, including the selection direction when
// invoked in the originating view. Other views map their own endpoints.
func (e *Editor) Undo() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.Session().undo(e)
}

// Redo replays an undone edit with the same view rules as Undo.
func (e *Editor) Redo() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.Session().redo(e)
}

// InsertElement inserts an atomic text unit and returns it. Line breaks become spaces
// so its line-local range remains valid. SpaceAfter requests a trailing space. Spaces also
// protect grapheme boundaries when adjacent clusters would join. Empty bodies insert nothing.
func (e *Editor) InsertElement(spec ElementSpec) Element {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.ensure()
	start, end := e.replacementRange()
	return e.Session().insertElement(e, start, end, spec)
}

// ReplaceElement uses the range rules of [Editor.Replace] and the separator
// rules of [Editor.InsertElement]. It replaces the range in a single undo
// step without first moving the cursor or changing the selection.
func (e *Editor) ReplaceElement(line, start, end int, spec ElementSpec) Element {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	from, to := e.lineRange(line, start, end)
	return e.Session().insertElement(e, from, to, spec)
}

// Elements is every element in the text, in the order they appear. The slice is a
// copy: a caller cannot move an element by writing to it.
func (e *Editor) Elements() []Element {
	s := e.Session()
	out := make([]Element, 0, len(s.marks))
	row := s.origin
	for _, m := range s.marks {
		row = row.seek(s.lines, m.Start)
		out = append(out, s.element(m, row).snapshot())
	}
	return out
}

// ElementAt is the element covering a position, and whether there is one. The end is
// exclusive, so the position just after an element is outside it. Out-of-range
// positions return false.
func (e *Editor) ElementAt(at text.Position) (Element, bool) {
	s := e.Session()
	if at.Line < 0 || at.Line >= len(s.lines) || at.Byte < 0 || at.Byte >= len(s.lines[at.Line]) {
		return Element{}, false
	}
	el, ok := s.elementIn(at.Line, at.Byte, at.Byte+1)
	return el.snapshot(), ok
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

// ForgetHistory ends the lifetime of edits no longer available to Undo or Redo.
// Current document elements remain live.
func (e *Editor) ForgetHistory() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.endTyping()
	e.Session().forgetHistory()
}
