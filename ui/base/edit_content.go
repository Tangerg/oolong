package base

import (
	"iter"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/text"
)

// EditContent is an immutable copy of editor text with its elements. The zero value is
// empty.
type EditContent struct {
	value string
	marks []elementMark
}

// Capture copies the bytes [start, end). An element that is cut, or whose edge would join
// other text, becomes plain text. A range outside the document or an end inside a character
// panics.
func (s *EditSession) Capture(start, end int) EditContent {
	value := s.Text()
	part := value[start:end]
	if start < len(value) && !utf8.RuneStart(value[start]) || end < len(value) && !utf8.RuneStart(value[end]) {
		panic("base: edit content range splits a UTF-8 character")
	}
	clipped := len(part) != len(value)
	if clipped {
		part = strings.Clone(part)
	}
	content := EditContent{value: part}
	for _, mark := range s.marks {
		if mark.Start < start || mark.End > end {
			continue
		}
		mark.Start -= start
		mark.End -= start
		mark.Kind.leading = mark.Kind.leading && mark.Start > 0
		mark.Kind.trailing = mark.Kind.trailing && mark.End < len(part)
		if clipped && (!text.IsClusterBoundary(part, mark.Start) || !text.IsClusterBoundary(part, mark.End)) {
			continue
		}
		content.marks = append(content.marks, mark)
	}
	return content
}

func (c EditContent) Text() string { return c.value }

// Project returns the text with each element replaced by the result of render. An empty
// result also removes the spaces that belong to the element, as [Editor.RemoveElement]
// does. A nil render changes nothing.
func (c EditContent) Project(render func(ElementID, ElementKind, string) string) string {
	if render == nil || len(c.marks) == 0 {
		return c.value
	}
	var result strings.Builder
	from := 0
	for _, mark := range c.marks {
		body := render(mark.Kind.ElementID, mark.Kind.kind, c.value[mark.Start:mark.End])
		start, end := mark.Start, mark.End
		if body == "" {
			start, end = elementExtent(mark)
		}
		result.WriteString(c.value[from:start])
		result.WriteString(body)
		from = end
	}
	result.WriteString(c.value[from:])
	return result.String()
}

// ElementIDs yields the byte offset and the ID of each element, in order.
func (c EditContent) ElementIDs() iter.Seq2[int, ElementID] {
	return func(yield func(int, ElementID) bool) {
		for _, mark := range c.marks {
			if !yield(mark.Start, mark.Kind.ElementID) {
				return
			}
		}
	}
}

// SetContent replaces the document in one undoable edit. It panics for elements of another
// session.
func (e *Editor) SetContent(content EditContent) {
	e.applyContent(content, recordEdit, e.finishReplacement)
}

// EditorSnapshot is a document with a cursor, without the undo history.
type EditorSnapshot struct {
	Content EditContent
	Cursor  text.Position
}

func (e *Editor) Snapshot() EditorSnapshot {
	s := e.Session()
	return EditorSnapshot{Content: s.Capture(0, s.byteLength()), Cursor: e.Cursor()}
}

// Restore replaces the document and the cursor and starts a new undo history. It panics for
// elements of another session and for an invalid affinity.
func (e *Editor) Restore(snapshot EditorSnapshot) {
	if err := snapshot.Cursor.Affinity.Validate(); err != nil {
		panic(err)
	}
	e.applyContent(snapshot.Content, discardEdits, func(_ text.Position, changed bool) {
		e.finishReplacement(snapshot.Cursor, changed)
	})
}

func (e *Editor) applyContent(content EditContent, history editHistoryPolicy, settle func(text.Position, bool)) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	s := e.Session()
	for _, mark := range content.marks {
		if mark.Kind.owner != s.elementOwner {
			panic("base: edit content contains elements from another session")
		}
	}
	content.value = s.restoredText(content)
	s.replaceContent(e, content, history, settle)
}

// restoredText expects printable text. For a single line it only turns each line break into
// one space, so the marks stay in place.
func (s *EditSession) restoredText(content EditContent) string {
	if s.oneLine() {
		return text.SingleLine(content.value)
	}
	return content.value
}
