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

// moveTo takes the anchor along if there is no selection.
func (e *Editor) moveTo(caret text.Position) {
	e.desiredColumn = editorColumn{}
	if e.selection == editorSelectionNone {
		e.place(caret, caret)
	} else {
		e.place(e.anchor, caret)
	}
}

// place does not count another affinity, because both sides of a wrap are the same place in
// the text.
func (e *Editor) place(anchor, caret text.Position) {
	if anchor.Compare(e.anchor) != 0 || caret.Compare(e.caret) != 0 {
		e.location++
	}
	e.anchor, e.caret = anchor, caret
}

func (e *Editor) MoveLeft()  { e.moveHorizontal(text.Backward, text.PrevCluster) }
func (e *Editor) MoveRight() { e.moveHorizontal(text.Forward, nextClusterBoundary) }

func (e *Editor) MoveWordLeft()  { e.moveHorizontal(text.Backward, wordStart) }
func (e *Editor) MoveWordRight() { e.moveHorizontal(text.Forward, wordEnd) }

func (e *Editor) moveHorizontal(direction text.Affinity, boundary func(string, int) int) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	defer e.revealCursor()
	e.endTyping()
	e.moveTo(e.session.stepCaret(e.caret, direction, boundary))
}

func (s *EditSession) stepCaret(at text.Position, direction text.Affinity, boundary func(string, int) int) text.Position {
	at.Affinity = text.Forward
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
	e.endTyping()
	e.moveTo(text.Position{Line: e.caret.Line})
}

func (e *Editor) MoveLineEnd() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	defer e.revealCursor()
	e.endTyping()
	e.moveTo(text.Position{Line: e.caret.Line, Byte: len(e.session.lines[e.caret.Line])})
}

// wordStart goes by [text.Class], so that Han, Kana and Hangul end where Latin text
// begins, which no space marks.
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

// nextClusterBoundary expects at to be a boundary, so the text before it is not scanned.
func nextClusterBoundary(s string, at int) int {
	return at + text.NextCluster(s[at:], 0)
}

// visualHit drops the affinity of the hit when it moves to an element's edge, which can be
// in another row.
func (e *Editor) visualHit(projection *text.Layout, point image.Point, direction text.Affinity) text.Position {
	hit := projection.Hit(point)
	if snapped := e.session.snapElementBoundary(hit.Line, hit.Byte, direction); snapped != hit.Byte {
		hit.Byte, hit.Affinity = snapped, text.Forward
	}
	return hit
}

func (e *Editor) MoveUp() { e.moveRow(-1) }

func (e *Editor) MoveDown() { e.moveRow(1) }

// moveRow keeps the column it started in, even across shorter rows.
func (e *Editor) moveRow(delta int) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	defer e.revealCursor()
	e.endTyping()
	width := e.presentation.Value().width
	// Snapping against the movement could return to the same row of a wrapped element.
	affinity := text.Backward
	if delta > 0 {
		affinity = text.Forward
	}
	if width <= 0 {
		// Before the first frame there are no wrapped rows, so move by lines. Keep the column: a
		// byte offset could split a character of the other line.
		column := text.ColumnOf(e.session.lines[e.caret.Line], e.caret.Byte)
		column = e.desiredColumn.resolve(column)
		target := min(max(e.caret.Line+delta, 0), len(e.session.lines)-1)
		if target == e.caret.Line {
			return
		}
		at := text.OffsetAt(e.session.lines[target], column)
		e.moveTo(text.Position{Line: target, Byte: e.session.snapElementBoundary(target, at, affinity)})
		e.desiredColumn = editorColumn{cells: column, valid: true}
		return
	}
	projection := e.layoutFor(width)
	point := projection.Caret(e.caret)
	column := e.desiredColumn.resolve(point.X)
	target := point.Y + delta
	if target < 0 || target >= projection.Len() {
		return
	}
	e.moveTo(e.visualHit(projection, image.Pt(column, target), affinity))
	e.desiredColumn = editorColumn{cells: column, valid: true}
}

// editorMovement is one movement of the cursor, with the actions that move and that extend
// the selection and their default chords; extending adds Shift. Do and DefaultEditorKeys
// both read this table.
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
