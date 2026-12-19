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
	kind  ElementKind
	value any
}

// ElementID names a retained mark within its originating edit session, including
// its undo history. It is comparable and does not retain the document.
type ElementID struct {
	owner  *byte
	serial uint64
	data   *elementData
}

// Value returns the host value captured by this identity, or nil for the zero ID.
func (id ElementID) Value() any {
	if id.data == nil {
		return nil
	}
	return id.data.value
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

// offsetInLines is the read-only form used by render projections that must not
// initialize or otherwise mutate the editor they reflect.
func offsetInLines(lines []string, c text.Position) int {
	if len(lines) == 0 {
		return 0
	}
	line := min(max(c.Line, 0), len(lines)-1)
	at := 0
	for i := range line {
		at += len(lines[i]) + 1
	}
	return at + min(max(c.Byte, 0), len(lines[line]))
}

func (s *EditSession) joinsWhatPrecedes(at text.Position, body string) bool {
	if at.Line < 0 || at.Line >= len(s.lines) {
		return false
	}
	line := s.lines[at.Line]
	before := line[:min(max(at.Byte, 0), len(line))]
	return text.Joins(before, body)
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

func (s *editBuffer) byteLength() int {
	n := max(len(s.lines)-1, 0)
	for _, line := range s.lines {
		n += len(line)
	}
	return n
}

func (s *editBuffer) offsetOf(c text.Position) int {
	return offsetInLines(s.lines, c)
}

func (s *editBuffer) caretAt(at int) text.Position {
	for i, line := range s.lines {
		if at <= len(line) {
			return text.Position{Line: i, Byte: max(at, 0)}
		}
		at -= len(line) + 1
	}
	return s.end()
}

type elementBinding struct {
	*elementData
	space bool
}

type elementMark = text.Mark[elementBinding]

func (s *EditSession) elementOf(m elementMark) Element {
	el := s.elementRange(m)
	el.body = strings.Clone(s.lines[el.Line][el.Start:el.End])
	return el
}

func (s *EditSession) elementRange(m elementMark) Element {
	start := s.caretAt(m.Start)
	return Element{
		ID:    ElementID{owner: s.elementOwner, serial: m.ID, data: m.Kind.elementData},
		Kind:  m.Kind.kind,
		Line:  start.Line,
		Start: start.Byte,
		End:   start.Byte + (m.End - m.Start),
	}
}

func (s *EditSession) textBetween(start, end text.Position) string {
	if start.Line == end.Line {
		return s.lines[start.Line][start.Byte:end.Byte]
	}
	var b strings.Builder
	b.WriteString(s.lines[start.Line][start.Byte:])
	for i := start.Line + 1; i < end.Line; i++ {
		b.WriteByte('\n')
		b.WriteString(s.lines[i])
	}
	b.WriteByte('\n')
	b.WriteString(s.lines[end.Line][:end.Byte])
	return b.String()
}
