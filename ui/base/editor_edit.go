package base

import "github.com/Tangerg/oolong/ui/core/text"

// Insert inserts text at the cursor in one undo step.
func (e *Editor) Insert(s string) { e.insert(e.session.canonicalText(s), recordEdit) }

func (e *Editor) insert(value string, history editHistoryPolicy) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	if value == "" {
		// Inserting nothing still ends a typing run.
		e.endTyping()
		return
	}
	start, end := e.replacementRange()
	e.session.replace(e, editReplacement{start: start, end: end, text: value, history: history}, e.finishReplacement)
}

// Replace replaces the bytes [start, end) of line with value in one undo step and puts
// the cursor behind it. The range is clamped to the text and widened to whole grapheme
// clusters.
func (e *Editor) Replace(line, start, end int, value string) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	from, to := e.lineRange(line, start, end)
	s := e.session
	s.replace(e, editReplacement{start: from, end: to, text: s.canonicalText(value)}, e.finishReplacement)
}

func (e *Editor) lineRange(line, start, end int) (text.Position, text.Position) {
	session := e.session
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
	// Printable keeps a tab and drops a line break.
	e.insert(text.Printable(string(r)), coalesceEdit)
}

// Newline splits the line at the cursor. In a single-line editor it does nothing.
func (e *Editor) Newline() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	if e.oneLine() {
		e.endTyping()
		return
	}
	e.Insert("\n")
}

// DeleteBack deletes the cluster before the cursor. At the start of a line it joins the
// line with the one above.
func (e *Editor) DeleteBack() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	start := e.session.stepCaret(e.caret, text.Backward, text.PrevCluster)
	if start.Compare(e.caret) == 0 {
		e.endTyping()
		return
	}
	history := recordEdit
	if start.Line == e.caret.Line {
		history = coalesceEdit
	}
	e.session.replace(e, editReplacement{start: start, end: e.caret, history: history}, e.finishReplacement)
}

// DeleteForward deletes the cluster after the cursor. At the end of a line it joins the
// line with the one below.
func (e *Editor) DeleteForward() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	end := e.session.stepCaret(e.caret, text.Forward, nextClusterBoundary)
	if end.Compare(e.caret) == 0 {
		e.endTyping()
		return
	}
	e.session.replace(e, editReplacement{start: e.caret, end: end}, e.finishReplacement)
}

func (e *Editor) DeleteWordBack() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	start := e.session.stepCaret(e.caret, text.Backward, wordStart)
	e.killRange(start, e.caret, killBefore)
}

// Undo reverts the last edit of the session. The editor that made it gets its selection
// back; another one keeps its own cursor.
func (e *Editor) Undo() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.session.undo(e)
}

// Redo repeats the last edit that [Editor.Undo] reverted.
func (e *Editor) Redo() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.session.redo(e)
}

// InsertElement inserts an element at the cursor and returns it. Line breaks in it become
// spaces, and a space is added where it would join its neighbor. Without printable text
// nothing is inserted.
func (e *Editor) InsertElement(spec ElementSpec) Element {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	start, end := e.replacementRange()
	return e.session.insertElement(e, start, end, spec)
}

// ReplaceElement is [Editor.Replace] with an element, spaced as in [Editor.InsertElement].
func (e *Editor) ReplaceElement(line, start, end int, spec ElementSpec) Element {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	from, to := e.lineRange(line, start, end)
	return e.session.insertElement(e, from, to, spec)
}

// Elements returns the elements in document order.
func (e *Editor) Elements() []Element {
	s := e.session
	out := make([]Element, 0, len(s.marks))
	row := s.origin
	for _, m := range s.marks {
		row = row.seek(s.lines, m.Start)
		out = append(out, s.element(m, row).snapshot())
	}
	return out
}

// ElementAt returns the element that covers at. The position just behind an element is
// outside it.
func (e *Editor) ElementAt(at text.Position) (Element, bool) {
	s := e.session
	if at.Line < 0 || at.Line >= len(s.lines) || at.Byte < 0 || at.Byte >= len(s.lines[at.Line]) {
		return Element{}, false
	}
	el, ok := s.elementIn(at.Line, at.Byte, at.Byte+1)
	return el.snapshot(), ok
}

// RemoveElement deletes an element with its text and reports whether it was there.
func (e *Editor) RemoveElement(id ElementID) bool {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	start, end, found := e.session.elementRemoval(id)
	if !found {
		return false
	}
	e.session.replace(e, editReplacement{start: start, end: end}, e.finishReplacement)
	return true
}

// ForgetHistory drops all undo and redo steps.
func (e *Editor) ForgetHistory() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.endTyping()
	e.session.forgetHistory()
}
