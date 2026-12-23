package base

import (
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/text"
)

// InlineElement places an element at byte offset At of the text without elements. Elements
// at the same offset keep their order.
type InlineElement struct {
	At   int
	Spec ElementSpec
}

// Split separates the text from its elements and the spaces that belong to them. The
// elements lose their IDs.
func (c EditContent) Split() (string, []InlineElement) {
	if len(c.marks) == 0 {
		return c.value, nil
	}
	var plain strings.Builder
	inlines := make([]InlineElement, 0, len(c.marks))
	from := 0
	for _, m := range c.marks {
		start, end := elementExtent(m)
		plain.WriteString(c.value[from:start])
		from = end
		inlines = append(inlines, InlineElement{At: plain.Len(), Spec: ElementSpec{
			Kind: m.Kind.kind, Text: strings.Clone(c.value[m.Start:m.End]), Value: m.Kind.value, SpaceAfter: m.Kind.trailing,
		}})
	}
	plain.WriteString(c.value[from:])
	return plain.String(), inlines
}

// ResetContent replaces the document, moves the cursor to its end and starts a new undo
// history. elements are ordered by their byte offset in value. An invalid offset, or an
// element without printable text, panics.
func (e *Editor) ResetContent(value string, elements []InlineElement) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	s := e.Session()
	var out strings.Builder
	var content EditContent
	from := 0
	// An element is checked against the text up to the next one, which is empty for equal
	// offsets.
	for i := 0; i <= len(elements); i++ {
		to := len(value)
		if i < len(elements) {
			to = elements[i].At
			if to < from || to > len(value) || to < len(value) && !utf8.RuneStart(value[to]) {
				panic("base: invalid inline location")
			}
		}
		plain := s.canonicalText(value[from:to])
		if i > 0 {
			label, mark := s.newElement(out.Len(), out.String(), plain, elements[i-1].Spec)
			if label == "" {
				panic("base: empty inline element")
			}
			content.marks = append(content.marks, mark)
			out.WriteString(label)
		}
		out.WriteString(plain)
		from = to
	}
	content.value = out.String()
	s.replaceContent(e, content, discardEdits, e.finishReplacement)
}

// RemoveElements removes all elements of one kind in one undo step.
func (e *Editor) RemoveElements(kind ElementKind) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	s := e.Session()
	patch, change := s.removingElements(kind)
	if patch.lines == nil {
		return
	}
	cursor := change.Position(s.offsetOf(e.caret))
	s.apply(e, editProposal{patch: patch, change: change}, func(_ text.Position, changed bool) {
		at := s.caretAt(cursor)
		at.Affinity = e.caret.Affinity
		e.finishReplacement(at, changed)
	})
}

func (s *editBuffer) removingElements(kind ElementKind) (editPatch, ChangeMap) {
	var change ChangeMap
	var kept []elementMark
	removed := 0
	for i, mark := range s.marks {
		if mark.Kind.kind == kind {
			start, end := elementExtent(mark)
			if removed == 0 {
				kept = append(kept, s.marks[:i]...)
				change = singleChange(start, end, start)
			} else {
				change.more = append(change.more, changedSpan{start: start, oldEnd: end, newEnd: start - removed})
			}
			removed += end - start
		} else if removed != 0 {
			mark.Start -= removed
			mark.End -= removed
			kept = append(kept, mark)
		}
	}
	if removed == 0 {
		return editPatch{}, ChangeMap{}
	}

	first, last, _ := change.Bounds()
	start, end := s.caretAt(first), s.caretAt(last)
	var between strings.Builder
	if len(change.more) > 0 {
		source := s.textBetween(start, end)
		from := change.first.oldEnd
		for _, span := range change.more {
			between.WriteString(source[from-first : span.start-first])
			from = span.oldEnd
		}
	}
	patch, _ := s.linePatch(start, end, between.String())
	patch.marks = kept
	return patch, change
}
