package base

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/retention"
)

// editBuffer always has at least one line, which the caret of an empty document needs.
type editBuffer struct {
	lines  []string
	marks  []elementMark
	origin lineOrigin
}

func newEditBuffer() editBuffer { return editBuffer{lines: []string{""}} }

// lineOrigin is the first line of an edit. Its offset is the same before and after, so
// later lookups can start there.
type lineOrigin struct {
	line, offset int
}

// editPatch replaces count lines from start, and all marks. The history keeps only the
// lines that were replaced.
type editPatch struct {
	start lineOrigin
	count int
	lines []string
	marks []elementMark
}

// exchange applies p and returns the patch that undoes it. With preview, b stays intact,
// because an observer may still refuse the edit.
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

func (b *editBuffer) replacement(start, end text.Position, value string, insert []elementMark) (editPatch, ChangeMap, text.Position) {
	patch, caret := b.linePatch(start, end, value)
	edit := text.Edit{Start: patch.start.offset + start.Byte, End: b.offsetOf(end), Text: value}
	patch.marks = slices.Clone(b.marks)
	for i, m := range patch.marks {
		if m.Start == edit.End {
			patch.marks[i].Kind.leading = false
		}
		if m.End == edit.Start {
			patch.marks[i].Kind.trailing = false
		}
	}
	if len(patch.marks) > 0 {
		patch.marks = edit.Shift(patch.marks, b.byteLength())
	}
	if len(insert) > 0 {
		where, _ := slices.BinarySearchFunc(patch.marks, insert[0], func(mark, target elementMark) int { return mark.Start - target.Start })
		patch.marks = slices.Insert(patch.marks, where, insert...)
	}
	return patch, singleChange(edit.Start, edit.End, edit.Start+len(value)), caret
}

func (b *editBuffer) linePatch(start, end text.Position, value string) (editPatch, text.Position) {
	patch := editPatch{
		start: lineOrigin{line: start.Line, offset: b.offsetOf(start) - start.Byte},
		count: end.Line - start.Line + 1,
		lines: make([]string, strings.Count(value, "\n")+1),
	}
	last := len(patch.lines) - 1
	tail := b.lines[end.Line][end.Byte:]
	line := 0
	for part := range strings.SplitSeq(value, "\n") {
		var prefix, suffix string
		if line == 0 {
			prefix = b.lines[start.Line][:start.Byte]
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

func (b *editBuffer) end() text.Position {
	last := len(b.lines) - 1
	return text.Position{Line: last, Byte: len(b.lines[last])}
}

func (b *editBuffer) byteLength() int {
	return b.offsetOf(b.end())
}

func (b *editBuffer) offsetOf(c text.Position) int {
	if c.Line < b.origin.line {
		return offsetInLines(b.lines, c)
	}
	c.Line -= b.origin.line
	return b.origin.offset + offsetInLines(b.lines[b.origin.line:], c)
}

func (b *editBuffer) caretAt(at int) text.Position {
	row := b.origin.seek(b.lines, at)
	return text.Position{Line: row.line, Byte: min(max(at-row.offset, 0), len(b.lines[row.line]))}
}

// seek finds the line that contains at. Starting from o saves a scan from the top.
func (o lineOrigin) seek(lines []string, at int) lineOrigin {
	if at < o.offset {
		o = lineOrigin{}
	}
	for o.line < len(lines)-1 && at > o.offset+len(lines[o.line]) {
		o.offset += len(lines[o.line]) + 1
		o.line++
	}
	return o
}

func offsetInLines(lines []string, c text.Position) int {
	line := min(max(c.Line, 0), len(lines)-1)
	at := 0
	for i := range line {
		at += len(lines[i]) + 1
	}
	return at + min(max(c.Byte, 0), len(lines[line]))
}

func (b *editBuffer) textBetween(start, end text.Position) string {
	if start.Line == end.Line {
		return b.lines[start.Line][start.Byte:end.Byte]
	}
	var out strings.Builder
	out.WriteString(b.lines[start.Line][start.Byte:])
	for i := start.Line + 1; i < end.Line; i++ {
		out.WriteByte('\n')
		out.WriteString(b.lines[i])
	}
	out.WriteByte('\n')
	out.WriteString(b.lines[end.Line][:end.Byte])
	return out.String()
}
