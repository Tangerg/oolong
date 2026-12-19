package base

import (
	"slices"
	"sort"
	"strings"

	"github.com/Tangerg/oolong/ui/core/text"
)

// ElementKind lets a host tell one family of atomic elements from another.
//
// The package assigns no meanings. What an element stands for — a file the user
// picked, an image they dropped, somebody they mentioned — is the program's business;
// what is this package's business is that the text behaves as one thing.
type ElementKind uint8

// ElementSpec binds a label to an optional host value before the edit is published.
// Values are shared with snapshots and undo history. Treat them as immutable.
type ElementSpec struct {
	Kind  ElementKind
	Text  string
	Value any
	// SpaceAfter inserts a removable space. Editing that boundary releases the space.
	SpaceAfter bool
}

type elementData struct {
	owner *byte
	kind  ElementKind
	value any
}

// ElementID names a retained mark within its originating edit session, including
// its undo history. It is comparable and does not retain the document.
type ElementID struct{ *elementData }

// Value returns the host value captured by this identity, or nil for the zero ID.
func (id ElementID) Value() any {
	if id.elementData == nil {
		return nil
	}
	return id.value
}

// Element is an atomic run of editor text: movement skips it and deletion removes
// it whole. Editing may join its boundary to a neighboring grapheme, ending its
// identity without removing the text. Undo restores the identity and its value together.
type Element struct {
	// ID is unique to the edit session and stable for as long as the element exists.
	ID   ElementID
	Kind ElementKind
	// Line is the logical line the element sits on, and Start and End its byte range
	// within that line, the end exclusive.
	//
	// An element never spans a line break. There is nothing to show for one that did:
	// what makes it one thing on screen is that it is one run of cells.
	Line       int
	Start, End int
	body       string
}

// Text returns the content captured with this element's coordinates. Further
// edits cannot make an old snapshot read a replacement range.
func (el Element) Text() string { return el.body }

// A separator must stay outside the atomic element. Trim an edge cluster if
// it would absorb that space. Insertion checks the actual neighboring text.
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

// clusterPosition is the closest caret position toward affinity when at falls
// inside a grapheme cluster. Editing can change segmentation across the insertion boundary,
// so start+len(inserted) is not by itself proof that a cursor can still sit there.
func clusterPosition(line string, at int, affinity text.Affinity) int {
	at = min(max(at, 0), len(line))
	if affinity == text.Backward && at < len(line) {
		return text.PrevCluster(line, at+1)
	}
	return text.NextCluster(line, at-1)
}

func (s *EditSession) normalizeCaret(at text.Position, affinity text.Affinity) text.Position {
	at.Line = min(max(at.Line, 0), len(s.lines)-1)
	at.Byte = clusterPosition(s.lines[at.Line], at.Byte, affinity)
	at.Byte = s.snapElementBoundary(at.Line, at.Byte, affinity)
	return at
}

func (s *editBuffer) snapElementBoundary(line, byteOffset int, affinity text.Affinity) int {
	el, ok := s.elementIn(line, byteOffset, byteOffset)
	if !ok {
		return byteOffset
	}
	if affinity == text.Forward {
		return el.End
	}
	return el.Start
}

// Committed marks are ordered, disjoint and confined to one line.
// Only the first mark ending after start can be the first intersection.
func (s *editBuffer) elementIn(line, start, end int) (Element, bool) {
	if len(s.marks) == 0 {
		return Element{}, false
	}
	offset := s.offsetOf(text.Position{Line: line})
	i := sort.Search(len(s.marks), func(i int) bool { return s.marks[i].End > offset+start })
	if i == len(s.marks) || !s.marks[i].Intersects(offset+start, offset+end) {
		return Element{}, false
	}
	m := s.marks[i]
	return s.element(m, lineOrigin{line: line, offset: offset}), true
}

func (s *editBuffer) settleMarks() {
	row := s.origin
	s.marks = slices.DeleteFunc(s.marks, func(m elementMark) bool {
		row = row.seek(s.lines, m.Start)
		line := s.lines[row.line]
		return !text.IsClusterBoundary(line, m.Start-row.offset) || !text.IsClusterBoundary(line, m.End-row.offset)
	})
}

type elementBinding struct {
	ElementID
	leading, trailing bool
}

type elementMark = text.Mark[elementBinding]

// A separator protects the seam but stays outside the atomic label. Editing
// the seam releases it even when the new byte at that position is also a space.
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
	if s.elementOwner == nil {
		s.elementOwner = new(byte)
	}
	return ElementID{&elementData{owner: s.elementOwner, kind: kind, value: value}}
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

// Internal lookups borrow the line. Only an escaping snapshot needs
// to detach its label from the rest of the document.
func (s *editBuffer) element(m elementMark, row lineOrigin) Element {
	start, end := m.Start-row.offset, m.End-row.offset
	return Element{
		ID:    m.Kind.ElementID,
		Kind:  m.Kind.kind,
		Line:  row.line,
		Start: start,
		End:   end,
		body:  s.lines[row.line][start:end],
	}
}

func (el Element) snapshot() Element {
	el.body = strings.Clone(el.body)
	return el
}
