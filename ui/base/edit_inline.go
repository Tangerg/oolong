package base

import (
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/text"
)

// InlineElement places an element at a byte boundary in the text without elements.
// Equal offsets retain document order.
type InlineElement struct {
	At   int
	Spec ElementSpec
}

// Split separates the editable text from atomic occurrences and their owned spaces.
// The result carries values, never session identities.
func (c EditContent) Split() (string, []InlineElement) {
	if len(c.marks) == 0 {
		return c.value, nil
	}
	var plain strings.Builder
	inlines := make([]InlineElement, 0, len(c.marks))
	from := 0
	for i, m := range c.marks {
		plain.WriteString(c.value[from:m.Start])
		from = elementRemovalEnd(c.value, c.marks, i)
		inlines = append(inlines, InlineElement{At: plain.Len(), Spec: ElementSpec{
			Kind: m.Kind.kind, Text: strings.Clone(c.value[m.Start:m.End]), Value: m.Kind.value, SpaceAfter: from > m.End,
		}})
	}
	plain.WriteString(c.value[from:])
	return plain.String(), inlines
}

// ResetContent installs a new baseline with the caret at its end, publishing at
// most once. Locations address the supplied UTF-8 text in ascending byte order.
// Invalid offsets and labels with no printable body panic before publication.
func (e *Editor) ResetContent(value string, elements []InlineElement) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	s := e.Session()
	s.requireMutable()
	var out strings.Builder
	var content EditContent
	from := 0
	for _, item := range elements {
		at := item.At
		if at < from || at > len(value) || at < len(value) && !utf8.RuneStart(value[at]) {
			panic("base: invalid inline location")
		}
		out.WriteString(s.canonicalText(value[from:at]))
		body := elementBody(item.Spec.Text)
		if body == "" {
			panic("base: empty inline element")
		}
		if text.Joins(out.String(), body) {
			out.WriteByte(' ')
		}
		space := item.Spec.SpaceAfter || text.Joins(body, value[at:])
		mark := s.newMark(out.Len(), body, item.Spec, space)
		content.marks = append(content.marks, mark)
		content.owner = s.elementOwner
		out.WriteString(body)
		if space {
			out.WriteByte(' ')
		}
		from = at
	}
	out.WriteString(s.canonicalText(value[from:]))
	content.value = out.String()
	e.applyContent(content, discardEdits, e.finishReplacement)
}

// RemoveElements removes a family of elements in one undo step, retaining the
// other identities. The caret follows its original text.
func (e *Editor) RemoveElements(kind ElementKind) {
	s := e.Session()
	full := e.Snapshot().Content
	var out strings.Builder
	next := EditContent{owner: full.owner}
	cursor := s.offsetOf(e.caret)
	from := 0
	for i, m := range full.marks {
		if m.Kind.kind != kind {
			delta := from - out.Len()
			m.Start -= delta
			m.End -= delta
			next.marks = append(next.marks, m)
			continue
		}
		out.WriteString(full.value[from:m.Start])
		from = elementRemovalEnd(full.value, full.marks, i)
		cursor -= min(max(cursor-out.Len(), 0), from-m.Start)
	}
	if from == 0 {
		return
	}
	out.WriteString(full.value[from:])
	next.value = out.String()
	e.applyContent(next, recordEdit, func(_ text.Position, changed bool) { e.finishReplacement(s.caretAt(cursor), changed) })
}
