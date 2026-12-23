package base

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/retention"
)

// editBuffer always holds at least one line, so a caret has somewhere to stand in an
// empty document.
type editBuffer struct {
	lines  []string
	marks  []elementMark
	origin lineOrigin
}

func newEditBuffer() editBuffer { return editBuffer{lines: []string{""}} }

// The first replaced line starts at the same document byte before and
// after an edit. Nearby edits and mark lookups can start their scan there.
type lineOrigin struct {
	line, offset int
}

// An edit replaces one run of logical lines and the document-wide marks.
// The session owns the only mutable line table. History retains just the
// displaced strings and takes ownership of the previous marks.
type editPatch struct {
	start lineOrigin
	count int
	lines []string
	marks []elementMark
}

// exchange transfers whole tables when the edit spans the document.
// For a partial edit, only element admission can still observe or reject
// the proposed change, so only that path needs a separate line table.
func (p editPatch) exchange(b editBuffer, preview bool) (editBuffer, editPatch) {
	next := editBuffer{origin: p.start, lines: p.lines, marks: p.marks}
	undo := editPatch{start: p.start, count: len(p.lines), lines: b.lines, marks: b.marks}
	if p.count == len(b.lines) {
		return next, undo
	}
	first, limit := p.start.line, p.start.line+p.count
	undo.lines = slices.Clone(b.lines[first:limit])
	if preview {
		next.lines = slices.Concat(b.lines[:first], p.lines, b.lines[limit:])
	} else {
		next.lines = retention.Trim(slices.Replace(b.lines, first, limit, p.lines...))
	}
	return next, undo
}

func (s *editBuffer) replacement(start, end text.Position, value string, insert []elementMark) (editPatch, ChangeMap, text.Position) {
	patch, caret := s.linePatch(start, end, value)
	edit := text.Edit{Start: patch.start.offset + start.Byte, End: s.offsetOf(end), Text: value}
	patch.marks = slices.Clone(s.marks)
	for i, m := range patch.marks {
		if m.Start == edit.End {
			patch.marks[i].Kind.leading = false
		}
		if m.End == edit.Start {
			patch.marks[i].Kind.trailing = false
		}
	}
	if len(patch.marks) > 0 {
		patch.marks = edit.Shift(patch.marks, s.byteLength())
	}
	if len(insert) > 0 {
		where, _ := slices.BinarySearchFunc(patch.marks, insert[0], func(a, b elementMark) int { return a.Start - b.Start })
		patch.marks = slices.Insert(patch.marks, where, insert...)
	}
	return patch, singleChange(edit.Start, edit.End, edit.Start+len(value)), caret
}

func (s *editBuffer) linePatch(start, end text.Position, value string) (editPatch, text.Position) {
	patch := editPatch{
		start: lineOrigin{line: start.Line, offset: s.offsetOf(start) - start.Byte},
		count: end.Line - start.Line + 1,
		lines: make([]string, strings.Count(value, "\n")+1),
	}
	last := len(patch.lines) - 1
	tail := s.lines[end.Line][end.Byte:]
	line := 0
	for part := range strings.SplitSeq(value, "\n") {
		var prefix, suffix string
		if line == 0 {
			prefix = s.lines[start.Line][:start.Byte]
		}
		if line == last {
			suffix = tail
		}
		patch.lines[line] = ownedEditLine(prefix, part, suffix)
		line++
	}
	caret := text.Position{Line: start.Line + last, Byte: len(patch.lines[last]) - len(tail)}
	return patch, caret
}

func (s *editBuffer) end() text.Position {
	last := len(s.lines) - 1
	return text.Position{Line: last, Byte: len(s.lines[last])}
}

func (s *editBuffer) byteLength() int {
	return s.offsetOf(s.end())
}

func (s *editBuffer) offsetOf(c text.Position) int {
	if c.Line < s.origin.line {
		return offsetInLines(s.lines, c)
	}
	c.Line -= s.origin.line
	return s.origin.offset + offsetInLines(s.lines[s.origin.line:], c)
}

func (s *editBuffer) caretAt(at int) text.Position {
	row := s.origin.seek(s.lines, at)
	return text.Position{Line: row.line, Byte: min(max(at-row.offset, 0), len(s.lines[row.line]))}
}

// Marks are ordered by document offset. A local copy of the origin can
// locate a whole sequence without rescanning the preceding lines.
func (p lineOrigin) seek(lines []string, at int) lineOrigin {
	if at < p.offset {
		p = lineOrigin{}
	}
	for p.line < len(lines)-1 && at > p.offset+len(lines[p.line]) {
		p.offset += len(lines[p.line]) + 1
		p.line++
	}
	return p
}

func offsetInLines(lines []string, c text.Position) int {
	line := min(max(c.Line, 0), len(lines)-1)
	at := 0
	for i := range line {
		at += len(lines[i]) + 1
	}
	return at + min(max(c.Byte, 0), len(lines[line]))
}

func (s *editBuffer) textBetween(start, end text.Position) string {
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
