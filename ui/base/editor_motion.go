package base

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
)

type editorColumn struct {
	cells int
	valid bool
}

func (c editorColumn) resolve(current int) int {
	if c.valid {
		return c.cells
	}
	return current
}

func (e *Editor) MoveLeft()  { e.moveHorizontal(text.Backward, text.PrevCluster) }
func (e *Editor) MoveRight() { e.moveHorizontal(text.Forward, nextClusterBoundary) }

func (e *Editor) MoveWordLeft()  { e.moveHorizontal(text.Backward, wordStart) }
func (e *Editor) MoveWordRight() { e.moveHorizontal(text.Forward, wordEnd) }

func (e *Editor) moveHorizontal(direction text.Affinity, boundary func(string, int) int) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	defer e.revealCursor()
	e.ensure()
	e.endTyping()
	e.desiredColumn = editorColumn{}
	e.affinity = text.Forward
	e.caret = e.Session().stepCaret(e.caret, direction, boundary)
}

// Movement and deletion cross the same grapheme, word, element or hard newline.
func (s *EditSession) stepCaret(at Caret, direction text.Affinity, boundary func(string, int) int) Caret {
	line := s.lines[at.Line]
	switch {
	case direction == text.Backward && at.Byte == 0:
		if at.Line > 0 {
			at.Line--
			at.Byte = len(s.lines[at.Line])
		}
	case direction == text.Forward && at.Byte == len(line):
		if at.Line+1 < len(s.lines) {
			at.Line++
			at.Byte = 0
		}
	default:
		at.Byte = s.snapElementBoundary(at.Line, boundary(line, at.Byte), direction)
	}
	return at
}

func (e *Editor) MoveLineStart() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	defer e.revealCursor()
	e.ensure()
	e.endTyping()
	e.desiredColumn = editorColumn{}
	e.affinity = text.Forward
	e.caret.Byte = 0
}

func (e *Editor) MoveLineEnd() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	defer e.revealCursor()
	e.ensure()
	e.endTyping()
	e.desiredColumn = editorColumn{}
	e.affinity = text.Forward
	e.caret.Byte = len(e.Session().lines[e.caret.Line])
}

// A word is a run of one word class, as [text.Line.WordAt] selects it: Han,
// Kana and Hangul end where an alphabetic run begins, since no space marks
// that boundary. Motion skips the spaces and punctuation between words.
func wordStart(s string, i int) int {
	start := 0
	var run text.Class
	for at, cluster := range text.Clusters(s[:i]) {
		class := text.ClassOf(cluster)
		if class.InWord() && class != run {
			start = at
		}
		run = class
	}
	return start
}

func wordEnd(s string, i int) int {
	var run text.Class
	for at, cluster := range text.Clusters(s[i:]) {
		class := text.ClassOf(cluster)
		switch {
		case run.InWord() && class != run:
			return i + at
		case class.InWord():
			run = class
		}
	}
	return len(s)
}

// Known grapheme boundaries allow segmentation to resume here without rescanning the prefix.
func nextClusterBoundary(s string, at int) int {
	return at + text.NextCluster(s[at:], 0)
}

// A soft break has two visual positions at one byte offset; affinity chooses the row.
func (e *Editor) cursorPoint(projection *text.Layout) image.Point {
	return projection.Caret(text.Position{Line: e.caret.Line, Byte: e.caret.Byte, Affinity: e.affinity})
}

// A snapped element boundary can belong to a different row from the hit.
func (e *Editor) visualHit(projection *text.Layout, point image.Point, direction text.Affinity) text.Position {
	hit := projection.Hit(point)
	if snapped := e.Session().snapElementBoundary(hit.Line, hit.Byte, direction); snapped != hit.Byte {
		hit.Byte, hit.Affinity = snapped, text.Forward
	}
	return hit
}

func (e *Editor) setVisualCaret(position text.Position) {
	e.caret = Caret{Line: position.Line, Byte: position.Byte}
	e.affinity = position.Affinity
}

func (e *Editor) MoveUp() { e.moveRow(-1) }

func (e *Editor) MoveDown() { e.moveRow(1) }

// Preserve the desired column across short rows so repeated vertical movement cannot drift left.
func (e *Editor) moveRow(delta int) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	defer e.revealCursor()
	e.ensure()
	e.endTyping()
	width := e.geometry.read(&e.presentation).width
	// Snapping toward the movement avoids returning to the same wrapped atomic row.
	affinity := text.Backward
	if delta > 0 {
		affinity = text.Forward
	}
	if width <= 0 {
		// Nothing has been drawn yet, so there are no visual rows to move through.
		// Logical lines are the best available answer, but the horizontal coordinate
		// is still a terminal column rather than a byte offset. Copying the byte offset
		// to a UTF-8 line can put the cursor in the middle of a rune.
		column := text.ColumnOf(e.Session().lines[e.caret.Line], e.caret.Byte)
		column = e.desiredColumn.resolve(column)
		target := min(max(e.caret.Line+delta, 0), len(e.Session().lines)-1)
		if target == e.caret.Line {
			return
		}
		e.caret.Line = target
		e.affinity = text.Forward
		e.caret.Byte = e.Session().snapElementBoundary(target, text.OffsetAt(e.Session().lines[target], column), affinity)
		e.desiredColumn = editorColumn{cells: column, valid: true}
		return
	}
	projection := e.layoutFor(width)
	point := e.cursorPoint(projection)
	column := e.desiredColumn.resolve(point.X)
	target := point.Y + delta
	if target < 0 || target >= projection.Len() {
		return
	}
	// After a resize the desired column can fall beyond a full row, where
	// the insertion point belongs to the next row. Limit only this hit.
	point = image.Pt(min(column, width-1), target)
	e.setVisualCaret(e.visualHit(projection, point, affinity))
	e.desiredColumn = editorColumn{cells: column, valid: true}
}

// editorMovement is one caret movement: the action that moves, the action that
// extends the selection by the same movement, and the chords both answer to by
// default, with Shift added for extension. Do and DefaultEditorKeys both read this
// one table, so a movement cannot be bound without being runnable or the reverse.
//
// A movement answers to the readline chord a terminal has always sent for it and to
// the key the keyboard in front of the user labels it with, in that order.
type editorMovement struct {
	move, extend keymap.Action
	chords       []input.Chord
	run          func(*Editor)
}

var editorMovements = [...]editorMovement{
	{MoveLeft, ExtendLeft, []input.Chord{{Code: input.Left}}, (*Editor).MoveLeft},
	{MoveRight, ExtendRight, []input.Chord{{Code: input.Right}}, (*Editor).MoveRight},
	{MoveUp, ExtendUp, []input.Chord{{Code: input.Up}}, (*Editor).MoveUp},
	{MoveDown, ExtendDown, []input.Chord{{Code: input.Down}}, (*Editor).MoveDown},
	{MoveWordLeft, ExtendWordLeft, []input.Chord{input.Alt.Rune('b'), input.Ctrl.With(input.Left)}, (*Editor).MoveWordLeft},
	{MoveWordRight, ExtendWordRight, []input.Chord{input.Alt.Rune('f'), input.Ctrl.With(input.Right)}, (*Editor).MoveWordRight},
	{MoveLineStart, ExtendLineStart, []input.Chord{input.Ctrl.Rune('a'), {Code: input.Home}}, (*Editor).MoveLineStart},
	{MoveLineEnd, ExtendLineEnd, []input.Chord{input.Ctrl.Rune('e'), {Code: input.End}}, (*Editor).MoveLineEnd},
}
