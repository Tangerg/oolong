package base_test

import (
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func selected(v grid.View, w, h int, style grid.Style) [][2]int {
	var out [][2]int
	for y := range h {
		for x := range w {
			if c := gridtest.CellAt(v, x, y); c.Style == style {
				out = append(out, [2]int{x, y})
			}
		}
	}
	return out
}

func TestASelectionCanBeSeen(t *testing.T) {
	scenes := scenetest.For(t)

	mark := grid.Style{Attr: grid.Reverse}
	e := editorWith("hello world")
	eLook := e.Look()
	eLook.Selection = mark
	e.SetLook(eLook)
	for range 5 {
		e.Bindings().Handle(shift(input.Right))
	}

	s := grid.NewSurface(20, 2)
	scenes.Mount(e).Draw(s.View())

	got := selected(s.View(), 20, 2, mark)
	if len(got) != 5 {
		t.Fatalf("%d cells are marked, want the five selected: %v", len(got), got)
	}
	for i, cell := range got {
		if cell != [2]int{i, 0} {
			t.Errorf("marked cell %d is %v, want {%d 0}", i, cell, i)
		}
	}
}

func TestNoSelectionMarksNothing(t *testing.T) {
	scenes := scenetest.For(t)

	mark := grid.Style{Attr: grid.Reverse}
	e := editorWith("hello world")
	eLook := e.Look()
	eLook.Selection = mark
	e.SetLook(eLook)

	s := grid.NewSurface(20, 2)
	scenes.Mount(e).Draw(s.View())
	if got := selected(s.View(), 20, 2, mark); len(got) != 0 {
		t.Errorf("%v is marked with nothing selected", got)
	}
}

func TestAFieldWithoutASelectionStyleDrawsNoSelection(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("hello world")
	e.SelectAll()
	s := grid.NewSurface(20, 2)
	scenes.Mount(e).Draw(s.View())
	if got := selected(s.View(), 20, 2, grid.Style{Attr: grid.Reverse}); len(got) != 0 {
		t.Errorf("%v is marked without being asked", got)
	}
}

func TestSpansFollowTheWrap(t *testing.T) {
	const line = "the quick brown fox"
	e := editorWith(line)
	// At width 10 the text breaks before "brown".
	const secondRow = len("the quick ")
	spans := e.Spans(text.Position{Byte: 4}, text.Position{Byte: 15}, 10)
	if len(spans) != 2 {
		t.Fatalf("the range covers %d rows, want 2: %+v", len(spans), spans)
	}
	if want := (base.RowSpan{Row: 0, Col: 4, Width: secondRow - 4}); spans[0] != want {
		t.Errorf("the first row's span is %+v, want %+v", spans[0], want)
	}
	if want := (base.RowSpan{Row: 1, Col: 0, Width: 15 - secondRow}); spans[1] != want {
		t.Errorf("the second row's span is %+v, want %+v", spans[1], want)
	}
}

func TestSpansAcrossLines(t *testing.T) {
	e := editorWith("first\nsecond\nthird")
	spans := e.Spans(text.Position{Byte: 2}, text.Position{Line: 2, Byte: 3}, 20)
	if len(spans) != 3 {
		t.Fatalf("got %+v, want three rows", spans)
	}
	if spans[0].Col != 2 || spans[0].Width != 3 {
		t.Errorf("the first row's span is %+v, want columns 2..5", spans[0])
	}
	if spans[2].Col != 0 || spans[2].Width != 3 {
		t.Errorf("the last row's span is %+v, want columns 0..3", spans[2])
	}
}

func TestSpansAreInColumnsAndNotBytes(t *testing.T) {
	e := editorWith("中文ab")
	spans := e.Spans(text.Position{}, text.Position{Byte: len("中文")}, 20)
	if len(spans) != 1 {
		t.Fatalf("got %+v", spans)
	}
	if spans[0].Width != 4 {
		t.Errorf("two wide characters cover %d columns, want 4", spans[0].Width)
	}
}

func TestSpansOfABackwardsRangeAreTheSameRange(t *testing.T) {
	e := editorWith("hello")
	forward := e.Spans(text.Position{Byte: 1}, text.Position{Byte: 4}, 20)
	back := e.Spans(text.Position{Byte: 4}, text.Position{Byte: 1}, 20)
	if len(forward) != 1 || len(back) != 1 || forward[0] != back[0] {
		t.Errorf("forward %+v, backwards %+v", forward, back)
	}
}

func TestSpansOfNothing(t *testing.T) {
	e := editorWith("hello")
	for _, tc := range []struct {
		name     string
		from, to text.Position
		width    int
	}{
		{name: "no width", from: text.Position{}, to: text.Position{Byte: 3}, width: 0},
		{name: "an empty range", from: text.Position{Byte: 2}, to: text.Position{Byte: 2}, width: 20},
	} {
		if got := e.Spans(tc.from, tc.to, tc.width); len(got) != 0 {
			t.Errorf("%s covered %+v", tc.name, got)
		}
	}
	if got := e.SelectionSpans(20); len(got) != 0 {
		t.Errorf("a field with nothing selected covered %+v", got)
	}
}

func TestTheSelectionAndTheCursorAgree(t *testing.T) {
	scenes := scenetest.For(t)

	mark := grid.Style{Attr: grid.Reverse}
	e := editorWith("the quick brown fox jumps over")
	eLook := e.Look()
	eLook.Selection = mark
	e.SetLook(eLook)
	e.SetCursor(text.Position{})
	for range 25 {
		e.Bindings().Handle(shift(input.Right))
	}

	screen := grid.NewScreen(10, 6)
	frame := screen.Frame()
	scenes.Mount(e).Draw(frame)

	cursor := screen.Cursor()
	if !cursor.Visible {
		t.Fatal("no cursor was placed")
	}
	marked := selected(frame, 10, 6, mark)
	if len(marked) == 0 {
		t.Fatal("nothing was marked")
	}
	last := marked[len(marked)-1]
	if last[1] != cursor.Pos.Y {
		t.Errorf("the selection ends on row %d and the cursor is on row %d", last[1], cursor.Pos.Y)
	}
	if last[0]+1 != cursor.Pos.X {
		t.Errorf("the selection ends at column %d and the cursor is at %d", last[0], cursor.Pos.X)
	}
}

func click(x, y int) input.Mouse {
	return input.Mouse{Pos: image.Pt(x, y), Action: input.MouseDown, Button: input.ButtonLeft}
}

func drag(x int) input.Mouse {
	return input.Mouse{Pos: image.Pt(x, 0), Action: input.MouseDrag, Button: input.ButtonLeft}
}

func mouseAt(scenes *scenetest.Scope, e *base.Editor, ev input.Mouse, width int) bool {
	scenes.Mount(e).Draw(grid.NewSurface(max(width, 0), 32).View())
	return scenes.Mount(e).Handle(ev)
}

func TestAFieldCanBeClickedInto(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("hello world")
	if !mouseAt(scenes, e, click(6, 0), 20) {
		t.Fatal("the field ignored a click")
	}
	if line, col := e.Cursor().Line, e.Cursor().Byte; line != 0 || col != 6 {
		t.Errorf("the cursor is at %d:%d, want 0:6", line, col)
	}
}

func TestClickingLandsOnAClusterBoundary(t *testing.T) {
	scenes := scenetest.For(t)

	// Column 3 is the right half of 文.
	e := editorWith("中文ab")
	mouseAt(scenes, e, click(3, 0), 20)
	col := e.Cursor().Byte
	if col != len("中") {
		t.Errorf("the cursor is at byte %d, want the boundary at %d", col, len("中"))
	}
}

func TestClickingAWrappedRow(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("the quick brown fox jumps")
	// At width 10 the second row starts at "brown".
	mouseAt(scenes, e, click(0, 1), 10)
	col := e.Cursor().Byte
	if got := e.Text()[col:]; got != "brown fox jumps" {
		t.Errorf("the cursor landed before %q", got)
	}
}

func TestClickingBelowTheTextMeansTheEnd(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("one\ntwo")
	mouseAt(scenes, e, click(0, 8), 20)
	line, col := e.Cursor().Line, e.Cursor().Byte
	if line != 1 || col != len("two") {
		t.Errorf("the cursor is at %d:%d, want the end", line, col)
	}
}

func TestDraggingSelects(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("hello world")
	mouseAt(scenes, e, click(0, 0), 20)
	mouseAt(scenes, e, drag(5), 20)
	if got := e.Selected(); got != "hello" {
		t.Errorf("dragging selected %q, want %q", got, "hello")
	}
	mouseAt(scenes, e, input.Mouse{Pos: image.Pt(5, 0), Action: input.MouseUp}, 20)
	if got := e.Selected(); got != "hello" {
		t.Errorf("the selection did not survive the button coming up: %q", got)
	}
}

func TestAClickThatDidNotMoveSelectsNothing(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("hello world")
	mouseAt(scenes, e, click(3, 0), 20)
	mouseAt(scenes, e, input.Mouse{Pos: image.Pt(3, 0), Action: input.MouseUp}, 20)
	if got := e.Selected(); got != "" {
		t.Errorf("a click selected %q", got)
	}
}

func TestAClickReplacesTheSelectionBefore(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("hello world")
	e.SelectAll()
	mouseAt(scenes, e, click(2, 0), 20)
	if got := e.Selected(); got != "" {
		t.Errorf("the old selection survived a click: %q", got)
	}
}

func TestTheFieldIgnoresWhatIsNotItsToAnswer(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("hello")
	for _, ev := range []input.Mouse{
		{Pos: image.Pt(1, 0), Action: input.MouseDown, Button: input.ButtonRight},
		{Pos: image.Pt(1, 0), Action: input.MouseMove},
		{Pos: image.Pt(1, 0), Action: input.WheelDown},
		// This drag has no press before it.
		drag(3),
	} {
		if mouseAt(scenes, e, ev, 20) {
			t.Errorf("the field consumed %+v", ev)
		}
	}
	if mouseAt(scenes, e, click(1, 0), 0) {
		t.Error("the field answered a click in a box of no width")
	}
	if mouseAt(scenes, e, click(-1, -1), 20) {
		t.Error("the field answered a click outside it")
	}
}

func TestClickingStepsOverAnElement(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("")
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	mouseAt(scenes, e, click(3, 0), 40)
	col := e.Cursor().Byte
	if col != len("@main.go") {
		t.Errorf("a click inside the element put the cursor at %d, want past it", col)
	}
}

func TestClickingAgreesWithWhereTheTextWasDrawn(t *testing.T) {
	scenes := scenetest.For(t)

	const width = 12
	e := editorWith("中文 mixed 文字 with wide ones")
	screen := grid.NewScreen(width, 8)

	for y := range e.HeightForWidth(width) {
		for x := range width {
			mouseAt(scenes, e, click(x, y), width)
			frame := screen.Frame()
			scenes.Mount(e).Draw(frame)
			cursor := screen.Cursor()
			if !cursor.Visible {
				continue
			}
			if cursor.Pos.Y != y {
				t.Fatalf("a click at (%d,%d) put the cursor at (%d,%d)", x, y, cursor.Pos.X, cursor.Pos.Y)
			}
			if cursor.Pos.X > x {
				t.Fatalf("a click at (%d,%d) put the cursor at column %d", x, y, cursor.Pos.X)
			}
		}
	}
}

func TestClickingAnEmptyField(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	at, ok := e.At(4, 5, 20)
	if !ok {
		t.Fatal("a click in an empty field found nothing")
	}
	if at != (text.Position{}) {
		t.Errorf("it landed at %+v, want the start", at)
	}
}

func TestSpansOfARangeOutsideTheText(t *testing.T) {
	e := editorWith("one\ntwo")
	if got := e.Spans(text.Position{Line: 5}, text.Position{Line: 9}, 20); len(got) != 0 {
		t.Errorf("covered %+v", got)
	}
}

func TestDraggingUpwardsSelects(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("hello world")
	mouseAt(scenes, e, click(11, 0), 20)
	mouseAt(scenes, e, drag(6), 20)
	if got := e.Selected(); got != "world" {
		t.Errorf("dragging back selected %q, want %q", got, "world")
	}
}

func TestDraggingOffTheFieldChangesNothing(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("hello world")
	mouseAt(scenes, e, click(0, 0), 20)
	mouseAt(scenes, e, drag(2), 20)
	before := e.Selected()
	if mouseAt(scenes, e, drag(-5), 20) {
		t.Error("a drag outside the field was consumed")
	}
	if got := e.Selected(); got != before {
		t.Errorf("the selection became %q, want it left at %q", got, before)
	}
}

func TestClickingPastAWrappedRowStaysOnThatRow(t *testing.T) {
	scenes := scenetest.For(t)

	// The first row is "the quick " and leaves two columns free.
	const width = 12
	e := editorWith("the quick brown fox jumps")
	screen := grid.NewScreen(width, 6)

	mouseAt(scenes, e, click(11, 0), width)
	scenes.Mount(e).Draw(screen.Frame())
	if got := screen.Cursor(); got.Pos.Y != 0 {
		t.Errorf("the caret is on row %d, want the row that was clicked", got.Pos.Y)
	}

	e.SetCursor(text.Position{})
	for range len("the quick ") {
		e.Bindings().Handle(input.Key{Code: input.Right})
	}
	scenes.Mount(e).Draw(screen.Frame())
	if got := screen.Cursor(); got.Pos.Y != 1 {
		t.Errorf("a caret that arrived by moving is on row %d, want the next row", got.Pos.Y)
	}
}

func TestAffinityStopsApplyingWhenTheCursorMoves(t *testing.T) {
	scenes := scenetest.For(t)

	const width = 12
	e := editorWith("the quick brown fox jumps")
	screen := grid.NewScreen(width, 6)

	mouseAt(scenes, e, click(11, 0), width)
	scenes.Mount(e).Draw(screen.Frame())
	if got := screen.Cursor(); got.Pos.Y != 0 {
		t.Fatalf("the click did not put the caret on row 0")
	}

	e.Bindings().Handle(input.Key{Code: input.Right})
	e.Bindings().Handle(input.Key{Code: input.Left})
	scenes.Mount(e).Draw(screen.Frame())
	if got := screen.Cursor(); got.Pos.Y != 1 {
		t.Errorf("the caret is on row %d after moving away and back, want the next row", got.Pos.Y)
	}
}

func TestTypingAfterClickingPastARowGoesWhereTheCaretIs(t *testing.T) {
	scenes := scenetest.For(t)

	e := editorWith("the quick brown fox")
	mouseAt(scenes, e, click(11, 0), 12)
	e.Insert("X")
	if got := e.Text(); got != "the quick Xbrown fox" {
		t.Errorf("text = %q", got)
	}
}

func TestEditorPressRequiresTheDisplayedDocumentAndPolicy(t *testing.T) {
	scenes := scenetest.For(t)

	for _, mode := range []string{"multiline edit", "single-line edit", "mask change"} {
		t.Run(mode, func(t *testing.T) {
			e := base.NewEditor(base.EditorConfig{Initial: "abcd", SingleLine: mode != "multiline edit"})
			root := scenes.Mount(e)
			defer root.Root.Close()
			view := grid.NewSurface(20, 2).View()
			root.Draw(view)
			if mode == "mask change" {
				e.SetMask("**")
			} else {
				e.SetText("another answer")
			}
			before, col := e.Cursor().Line, e.Cursor().Byte
			if root.Handle(click(1, 0)) {
				t.Fatal("press applied to a different document projection")
			}
			if line, after := e.Cursor().Line, e.Cursor().Byte; line != before || after != col {
				t.Fatalf("stale press moved caret to (%d,%d)", line, after)
			}
			root.Draw(view)
			if !root.Handle(click(1, 0)) {
				t.Fatal("press failed after drawing the current document")
			}
		})
	}
}
