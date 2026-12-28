package base

import (
	"slices"
	"sort"
	"strings"

	"github.com/Tangerg/oolong/ui/core/text"
)

// ElementKind tells apart the elements of a program, such as files and mentions. The package
// gives it no meaning.
type ElementKind uint8

// ElementSpec describes a new element. Snapshots and the undo history share Value, so it
// must not change.
type ElementSpec struct {
	Kind  ElementKind
	Text  string
	Value any
	// SpaceAfter adds a space that is removed together with the element. An edit at that point
	// makes it ordinary text.
	SpaceAfter bool
}

type elementData struct {
	session *sessionID
	kind    ElementKind
	value   any
}

// ElementID identifies an element within its session, including the undo history. It is
// comparable and does not keep the document in memory.
type ElementID struct{ *elementData }

// Value returns the value of the [ElementSpec], or nil for the zero ID.
func (id ElementID) Value() any {
	if id.elementData == nil {
		return nil
	}
	return id.value
}

// Element is a run of text that the cursor skips and a deletion removes as a whole. If an
// edit joins its edge to other text it becomes plain text, and undo brings it back.
type Element struct {
	ID   ElementID
	Kind ElementKind
	// Line is the element's only line, and Start and End are its byte range in that line.
	Line       int
	Start, End int
	body       string
}

func (el Element) Text() string { return el.body }

// elementBody drops a cluster at either edge that would join a separator, which has to stay
// outside the element.
func elementBody(body string) string {
	body = oneLineText(body)
	if text.Joins(" ", body) {
		body = body[text.NextCluster(" "+body, 0)-1:]
	}
	if text.Joins(body, " ") {
		body = body[:text.PrevCluster(body+" ", len(body)+1)]
	}
	return body
}

func (s *EditSession) normalizeCaret(at text.Position, affinity text.Affinity) text.Position {
	at.Line = min(max(at.Line, 0), len(s.lines)-1)
	// An edit may have joined the text on both sides.
	at.Byte = text.NormalizeOffset(s.lines[at.Line], at.Byte, affinity)
	at.Byte = s.snapElementBoundary(at.Line, at.Byte, affinity)
	return at
}

func (b *editBuffer) snapElementBoundary(line, byteOffset int, affinity text.Affinity) int {
	el, ok := b.elementIn(line, byteOffset, byteOffset)
	if !ok {
		return byteOffset
	}
	if affinity == text.Forward {
		return el.End
	}
	return el.Start
}

// elementIn checks a single mark, because marks are ordered, disjoint and within one line.
func (b *editBuffer) elementIn(line, start, end int) (Element, bool) {
	if len(b.marks) == 0 {
		return Element{}, false
	}
	offset := b.offsetOf(text.Position{Line: line})
	i := sort.Search(len(b.marks), func(i int) bool { return b.marks[i].End > offset+start })
	if i == len(b.marks) || !b.marks[i].Intersects(offset+start, offset+end) {
		return Element{}, false
	}
	m := b.marks[i]
	return b.element(m, lineOrigin{line: line, offset: offset}), true
}

func (b *editBuffer) settleMarks() {
	row := b.origin
	b.marks = slices.DeleteFunc(b.marks, func(m elementMark) bool {
		row = row.seek(b.lines, m.Start)
		line := b.lines[row.line]
		return !text.IsClusterBoundary(line, m.Start-row.offset) || !text.IsClusterBoundary(line, m.End-row.offset)
	})
}

type elementBinding struct {
	ElementID
	leading, trailing bool
}

type elementMark = text.Mark[elementBinding]

// elementExtent includes the spaces that belong to the element. An edit at its edge releases
// them, even if it inserts a space.
func elementExtent(m elementMark) (int, int) {
	start, end := m.Start, m.End
	if m.Kind.leading {
		start--
	}
	if m.Kind.trailing {
		end++
	}
	return start, end
}

func (s *EditSession) newElementID(kind ElementKind, value any) ElementID {
	if s.id == nil {
		s.id = new(sessionID)
	}
	return ElementID{&elementData{session: s.id, kind: kind, value: value}}
}

func (s *EditSession) newElement(at int, left, right string, spec ElementSpec) (string, elementMark) {
	body := elementBody(spec.Text)
	if body == "" {
		return "", elementMark{}
	}
	binding := elementBinding{
		ElementID: s.newElementID(spec.Kind, spec.Value),
		leading:   text.Joins(left, body),
		trailing:  spec.SpaceAfter || text.Joins(body, right),
	}
	value := body
	if binding.leading {
		at++
		value = " " + value
	}
	if binding.trailing {
		value += " "
	}
	return value, elementMark{Kind: binding, Start: at, End: at + len(body), Atomic: true}
}

// element returns a body that still refers to the line. Clone it before it leaves the package.
func (b *editBuffer) element(m elementMark, row lineOrigin) Element {
	start, end := m.Start-row.offset, m.End-row.offset
	return Element{
		ID:    m.Kind.ElementID,
		Kind:  m.Kind.kind,
		Line:  row.line,
		Start: start,
		End:   end,
		body:  b.lines[row.line][start:end],
	}
}

func (el Element) snapshot() Element {
	el.body = strings.Clone(el.body)
	return el
}
