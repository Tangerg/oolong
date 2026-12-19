package base

import (
	"slices"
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

func (s *EditSession) snapElementBoundary(line, byteOffset int, affinity text.Affinity) int {
	if len(s.marks) == 0 {
		return byteOffset
	}
	lineStart := s.offsetOf(text.Position{Line: line})
	for _, mark := range s.marks {
		if mark.Within(lineStart + byteOffset) {
			// Committed elements are disjoint and end on grapheme boundaries.
			if affinity == text.Forward {
				return mark.End - lineStart
			}
			return mark.Start - lineStart
		}
	}
	return byteOffset
}

func (s *editBuffer) settleMarks() {
	s.marks = slices.DeleteFunc(s.marks, func(m elementMark) bool {
		return !s.spansWholeClusters(m)
	})
}

func (s *editBuffer) spansWholeClusters(m elementMark) bool {
	start, end := s.caretAt(m.Start), s.caretAt(m.End)
	if start.Line != end.Line {
		return false
	}
	line := s.lines[start.Line]
	return text.IsClusterBoundary(line, start.Byte) && text.IsClusterBoundary(line, end.Byte)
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

func (s *EditSession) elementOf(m elementMark) Element {
	el := s.elementRange(m)
	el.body = strings.Clone(s.lines[el.Line][el.Start:el.End])
	return el
}

func (s *EditSession) elementRange(m elementMark) Element {
	start := s.caretAt(m.Start)
	return Element{
		ID:    m.Kind.ElementID,
		Kind:  m.Kind.kind,
		Line:  start.Line,
		Start: start.Byte,
		End:   start.Byte + (m.End - m.Start),
	}
}
