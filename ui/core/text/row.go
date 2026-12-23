package text

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/persistent"
)

// Projector gives the text a drawable shows at a width, row by row. The rows belong to the
// caller, except for their strings.
type Projector interface{ Rows(width int) []Row }

// SequenceProjector also gives its rows as a shared sequence, which nobody may change. When
// content grows, [SharedRows] finds the rows of an earlier revision in it.
type SequenceProjector interface {
	Projector
	RowSequence(width int) persistent.Sequence[Row]
}

// SharedRows returns how many leading rows both sequences have from the same storage. It can
// miss equal ones.
func SharedRows(a, b persistent.Sequence[Row]) int {
	n := a.Shared(b)
	// The first incomplete chunk is copied, but its rows keep their spans.
	for end := min(a.Len(), b.Len()); n < end && a.At(n).shares(b.At(n)); {
		n++
	}
	return n
}

func (r Row) shares(other Row) bool {
	if r.Offset != other.Offset || r.SourceLine != other.SourceLine || r.Joined != other.Joined || r.Gap != other.Gap {
		return false
	}
	return len(r.Content) == len(other.Content) && (len(r.Content) == 0 || &r.Content[0] == &other.Content[0])
}

// Row is the text of one visual row.
//
// Content leaves out gutters, markers and other decoration, and Offset is the column it
// starts at. SourceLine is the line of the source, counted from one, or zero if unknown.
// Joined marks a row that continues the one above it, after the text in Gap, so a copy can
// undo the wrap.
type Row struct {
	Content    Line
	Offset     int
	SourceLine int
	Joined     bool
	Gap        string
}

func (r Row) Clone() Row {
	r.Content = r.Content.Clone()
	r.Gap = strings.Clone(r.Gap)
	return r
}

func CloneRows(rows []Row) []Row {
	if rows == nil {
		return nil
	}
	out := make([]Row, len(rows))
	for i, row := range rows {
		out[i] = row.Clone()
	}
	return out
}

// Separator returns what goes between the row above and this one when text is copied.
func (r Row) Separator() string {
	if r.Joined {
		return r.Gap
	}
	return "\n"
}

// Display returns the row without what a terminal does not show.
func (r Row) Display() Row {
	r.Content = r.Content.Display()
	r.Gap = projectDisplay(r.Gap).text
	return r
}

// JoinRows returns rows as copied text, with soft wraps undone.
func JoinRows(rows []Row) string {
	if len(rows) == 1 {
		return rows[0].Content.Display().String()
	}
	var size int
	for i, row := range rows {
		size += row.Content.ByteLen()
		if i > 0 {
			size += len(row.Separator())
		}
	}
	var b strings.Builder
	b.Grow(size)
	for i, row := range rows {
		row = row.Display()
		if i > 0 {
			b.WriteString(row.Separator())
		}
		for _, span := range row.Content {
			b.WriteString(span.Text)
		}
	}
	return b.String()
}

// ProjectedRows returns exactly height rows for d: its own where it has text, and blank ones
// otherwise. The first one starts a new line.
func ProjectedRows(d grid.Drawable, width, height int) []Row {
	if height <= 0 {
		return nil
	}
	rows := make([]Row, height)
	if projector, ok := d.(Projector); ok {
		projected := projector.Rows(width)
		for i, row := range projected[:min(len(projected), height)] {
			if i == 0 {
				row.Joined, row.Gap = false, ""
			}
			rows[i] = row
		}
	}
	return rows
}
