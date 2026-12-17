package base

import (
	"iter"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/text"
)

// EditContent is an immutable range of editor text and its complete atomic elements.
// Its zero value is empty. Payloads associated with element IDs belong to the host.
type EditContent struct {
	value string
	marks []elementMark
	owner *byte
}

// Capture copies the half-open byte range [start, end) of the current text.
// It panics for out-of-range or split UTF-8 positions. A partially included
// element, or one whose boundary joins a new grapheme, contributes ordinary
// text. Capturing does not advance the revision.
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
		mark.Kind.space = mark.Kind.space && mark.End < len(part)
		if clipped && (!text.IsClusterBoundary(part, mark.Start) || !text.IsClusterBoundary(part, mark.End)) {
			continue
		}
		content.marks = append(content.marks, mark)
	}
	if len(content.marks) != 0 {
		content.owner = s.elementOwner
	}
	return content
}

// Text returns the captured bytes.
func (c EditContent) Text() string { return c.value }

// Project renders a detached string, visiting complete elements in document order.
// Return the original text to keep an element or an empty string to omit it
// with the same separator rule as Editor.RemoveElement. A nil callback keeps all text.
func (c EditContent) Project(render func(ElementID, ElementKind, string) string) string {
	if render == nil || len(c.marks) == 0 {
		return c.value
	}
	var result strings.Builder
	from := 0
	for i, mark := range c.marks {
		result.WriteString(c.value[from:mark.Start])
		body := render(ElementID{owner: c.owner, serial: mark.ID, data: mark.Kind.elementData}, mark.Kind.kind, c.value[mark.Start:mark.End])
		result.WriteString(body)
		from = mark.End
		if body == "" {
			from = elementRemovalEnd(c.value, c.marks, i)
		}
	}
	result.WriteString(c.value[from:])
	return result.String()
}

// ElementIDs yields each element's starting byte offset in the capture and its
// original session identity, in document order.
func (c EditContent) ElementIDs() iter.Seq2[int, ElementID] {
	return func(yield func(int, ElementID) bool) {
		for _, mark := range c.marks {
			if !yield(mark.Start, ElementID{owner: c.owner, serial: mark.ID, data: mark.Kind.elementData}) {
				return
			}
		}
	}
}

// SetContent replaces the whole document in one undoable edit using the current
// line policy. Captured element IDs can only be restored to their original
// session. Supplying elements from another session panics before any change.
func (e *Editor) SetContent(content EditContent) {
	e.applyContent(content, recordEdit, e.finishReplacement)
}

// EditorSnapshot retains a document and caret, without carrying its undo history.
type EditorSnapshot struct {
	Content  EditContent
	Cursor   Caret
	Affinity text.Affinity
}

// Snapshot captures the current view and its atomic identities.
func (e *Editor) Snapshot() EditorSnapshot {
	s := e.Session()
	return EditorSnapshot{Content: s.Capture(0, s.byteLength()), Cursor: e.Cursor(), Affinity: e.affinity}
}

// Restore starts a fresh undo history and settles the caret before notifying
// observers. It panics for foreign atomic identities or an invalid affinity.
func (e *Editor) Restore(snapshot EditorSnapshot) {
	if err := snapshot.Affinity.Validate(); err != nil {
		panic(err)
	}
	e.applyContent(snapshot.Content, discardEdits, func(_ Caret, changed bool) {
		e.finishReplacementAt(snapshot.Cursor, snapshot.Affinity, changed)
	})
}

func (e *Editor) applyContent(content EditContent, history editHistoryPolicy, settle func(Caret, bool)) {
	if content.owner != nil && content.owner != e.Session().elementOwner {
		panic("base: edit content contains elements from another session")
	}
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.ensure()
	e.Session().replace(e, editReplacement{text: content.value, whole: true, marks: content.marks, history: history}, settle)
}
