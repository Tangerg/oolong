package text

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
)

// Projector supplies a drawable's text as safe rendered rows with soft-wrap
// metadata at a width. It does not promise a map back to a format's source.
type Projector interface{ Rows(width int) []Row }

// IncrementalProjector can prove that two projections share initial rows.
// RowsSince returns the number of unchanged rows and the remaining rows
// of Rows(width). The prefix must fit both drawables' projected heights
// at that width and match exactly, including styles and wrap metadata.
// The earlier projector may be unrelated or nil. Without proof of a shared
// prefix, return zero and all rows. Do not modify or retain earlier.
type IncrementalProjector interface {
	Projector
	RowsSince(width int, earlier Projector) (unchanged int, rest []Row)
}

// Row is the meaningful text of one visual row and where that text begins.
//
// Content excludes gutters, markers and other decoration. Offset keeps its columns
// aligned with the rendered row without putting decoration into copied or searched
// content. SourceLine is the one-based logical source line, when the producer has one;
// zero means unspecified. Joined and Gap make a width-induced break reversible: a
// copy can rejoin a wrapped paragraph while preserving a consumed space and not
// inventing one inside a long word.
type Row struct {
	Content    Line
	Offset     int
	SourceLine int
	Joined     bool
	Gap        string
}

// Clone returns the row with independently owned content and gap text.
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

// Separator is what goes between this row and the one above it in copied or searched
// logical text.
func (r Row) Separator() string {
	if r.Joined {
		return r.Gap
	}
	return "\n"
}

// Display is the row as it was drawn: its content and gap without what a terminal
// shows nothing for. Copied and searched text are made of displayed rows, so a
// control a producer left in cannot become text nobody saw.
func (r Row) Display() Row {
	r.Content = r.Content.Display()
	r.Gap = projectDisplay(r.Gap).text
	return r
}

// JoinRows is the logical text of rows as drawn, which is what copying them all
// takes: each displayed row after its [Row.Separator], so a soft wrap rejoins and a
// hard break stays a line break.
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

// ProjectedRows lays d's text projection at width over the height rows d draws: its
// own rows where it projects text, cut to height, and blank rows everywhere else. A
// composition placing drawables one under another reports these so its rows stay
// aligned with what it draws, including around content that projects no text.
// The first row starts a new line, even when d projects part of a paragraph.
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
			rows[i] = row.Clone()
		}
	}
	return rows
}
