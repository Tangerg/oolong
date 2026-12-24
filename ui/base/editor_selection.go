package base

import (
	"errors"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Anchor starts a selection at the cursor, or keeps the start of the current one.
func (e *Editor) Anchor() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.breakContinuation()
	if e.selection == editorSelectionNone {
		e.selection = editorSelecting
	}
}

func (e *Editor) SelectNone() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.breakContinuation()
	e.selection = editorSelectionNone
	e.place(e.caret, e.caret)
}

func (e *Editor) SelectAll() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	defer e.revealCursor()
	e.endTyping()
	e.selectRange(text.Position{}, e.session.end())
}

// selectRange selects nothing if both ends are the same place.
func (e *Editor) selectRange(anchor, caret text.Position) {
	e.selection, e.desiredColumn = editorSelectionNone, editorColumn{}
	if anchor.Compare(caret) != 0 {
		e.selection = editorSelecting
	}
	e.place(anchor, caret)
}

// Selection returns the selected range in document order. ok is false if it is empty.
func (e *Editor) Selection() (start, end text.Position, ok bool) {
	switch e.caret.Compare(e.anchor) {
	case -1:
		return e.caret, e.anchor, true
	case 1:
		return e.anchor, e.caret, true
	default:
		return text.Position{}, text.Position{}, false
	}
}

func (e *Editor) Selected() string {
	start, end, ok := e.Selection()
	if !ok {
		return ""
	}
	return e.session.textBetween(start, end)
}

func (e *Editor) DeleteSelection() bool {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	start, end, ok := e.Selection()
	if !ok {
		return false
	}
	e.session.replace(e, editReplacement{start: start, end: end}, e.finishReplacement)
	return true
}

// Copy copies the selection. Without one, and for a masked document, it does nothing.
// Without a clipboard it returns [errors.ErrUnsupported].
func (e *Editor) Copy() error {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	start, end, ok := e.Selection()
	if !ok {
		return nil
	}
	_, err := e.copyRange(start, end)
	return err
}

func (e *Editor) copyRange(start, end text.Position) (copied bool, err error) {
	switch {
	case e.Mask() != "":
		return false, nil
	case e.clipboard == nil:
		return false, errors.ErrUnsupported
	}
	if err := e.clipboard.Copy(e.session.textBetween(start, end)); err != nil {
		return false, err
	}
	return true, nil
}

// Cut copies the selection and then removes it. It fails like [Editor.Copy]. If the
// clipboard changes the text or the selection meanwhile, nothing is removed.
func (e *Editor) Cut() error {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.endTyping()
	start, end, selected := e.Selection()
	if !selected {
		return nil
	}
	target := e.Target()
	if copied, err := e.copyRange(start, end); !copied {
		return err
	}
	if target.Current(e) {
		e.DeleteSelection()
	}
	return nil
}

// Spans returns the cells between two positions, row by row. width includes the gutter.
func (e *Editor) Spans(from, to text.Position, width int) []RowSpan {
	gutter := e.gutterWidth()
	width = layout.Remaining(width, gutter)
	if width <= 0 {
		return nil
	}
	if e.Mask() != "" {
		if from.Line != 0 || to.Line != 0 {
			return nil
		}
		if to.Compare(from) < 0 {
			from, to = to, from
		}
		shown := e.shownLine()
		start, end := e.shownColumn(shown, from.Byte), e.shownColumn(shown, to.Byte)
		if end <= start {
			return nil
		}
		return []RowSpan{{Col: layout.Sum(gutter, start), Width: end - start}}
	}
	projection := e.layoutFor(width)
	var out []RowSpan
	for rect := range projection.TextRects(text.Range{Start: from, End: to}, 0, projection.Len()) {
		out = append(out, RowSpan{Row: rect.Min.Y, Col: layout.Sum(gutter, rect.Min.X), Width: rect.Dx()})
	}
	return out
}

func (e *Editor) SelectionSpans(width int) []RowSpan {
	start, end, ok := e.Selection()
	if !ok {
		return nil
	}
	return e.Spans(start, end, width)
}

// RowSpan is a run of cells. Row counts from the top of the text, not of the view.
type RowSpan struct {
	Row        int
	Col, Width int
}

// editorSelection says whether a movement extends the selection, which can still be empty.
type editorSelection uint8

const (
	editorSelectionNone editorSelection = iota
	editorSelecting
	editorDragging
)

// endDrag keeps the selection.
func (e *Editor) endDrag() bool {
	if e.selection != editorDragging {
		return false
	}
	e.selection = editorSelecting
	return true
}
