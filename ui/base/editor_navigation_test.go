package base_test

import (
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestEditorPreservesDesiredColumnAcrossWrappedElement(t *testing.T) {
	scenes := scenetest.For(t)

	for _, test := range []struct {
		name   string
		column int
		from   int
		to     int
		move   func(*base.Editor)
	}{
		{name: "down zero", column: 0, from: 0, to: 2, move: (*base.Editor).MoveDown},
		{name: "down nonzero", column: 1, from: 0, to: 2, move: (*base.Editor).MoveDown},
		{name: "up zero", column: 0, from: 2, to: 0, move: (*base.Editor).MoveUp},
		{name: "up nonzero", column: 1, from: 2, to: 0, move: (*base.Editor).MoveUp},
	} {
		t.Run(test.name, func(t *testing.T) {
			editor := base.NewEditor(base.EditorConfig{})
			editor.SetText("a\n\nwxyz")
			editor.SetCursor(text.Position{Line: 1})
			editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 1, Text: "abcdefg"})
			editor.SetCursor(text.Position{Line: test.from, Byte: test.column})
			fixture := scenes.Mount(editor)
			t.Cleanup(fixture.Root.Close)
			fixture.Draw(grid.NewSurface(4, 8).View())
			for range 4 {
				test.move(editor)
				line, byteOffset := editor.Cursor().Line, editor.Cursor().Byte
				if line == test.to {
					if byteOffset != test.column {
						t.Fatalf("vertical movement reached byte %d, want visual column %d", byteOffset, test.column)
					}
					return
				}
				editor.Elements()
				editor.HeightForWidth(4)
				editor.At(0, 0, 4)
				fixture.Draw(grid.NewSurface(4, 8).View())
			}
			t.Fatal("vertical movement did not reach the next logical line")
		})
	}
}

func TestVerticalMovementAimsForWhereTheCursorWasPutLast(t *testing.T) {
	for _, test := range []struct {
		name string
		put  func(*base.Editor)
		want int
	}{
		{"nowhere else", func(*base.Editor) {}, 5},
		{"a step away", (*base.Editor).MoveLeft, 1},
		{"at the start of the line", func(e *base.Editor) { e.SetCursor(text.Position{Line: 1}) }, 0},
		{"at the end of a selection of everything", (*base.Editor).SelectAll, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			editor := base.NewEditor(base.EditorConfig{Initial: "abcdef\nxy"})
			editor.SetCursor(text.Position{Byte: 5})
			editor.MoveDown()
			test.put(editor)
			editor.MoveUp()
			if got := editor.Cursor(); got != (text.Position{Byte: test.want}) {
				t.Fatalf("moving up reached %+v, want byte %d of the first line", got, test.want)
			}
		})
	}
}

func TestSharedEditorViewsKeepIndependentDesiredColumns(t *testing.T) {
	scenes := scenetest.For(t)

	session := base.NewEditSession(base.EditSessionConfig{Initial: "a\n\nwxyz"})
	first := base.NewEditor(base.EditorConfig{Session: session})
	first.SetCursor(text.Position{Line: 1})
	first.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 1, Text: "abcdefg"})
	views := []*base.Editor{first, base.NewEditor(base.EditorConfig{Session: session})}
	for column, editor := range views {
		editor.SetCursor(text.Position{Byte: column})
		fixture := scenes.Mount(editor)
		t.Cleanup(fixture.Root.Close)
		fixture.Draw(grid.NewSurface(4, 8).View())
	}
	for range 4 {
		for _, editor := range views {
			if line := editor.Cursor().Line; line < 2 {
				editor.MoveDown()
			}
		}
	}
	for column, editor := range views {
		if line, byteOffset := editor.Cursor().Line, editor.Cursor().Byte; line != 2 || byteOffset != column {
			t.Fatalf("view %d cursor = (%d,%d), want (2,%d)", column, line, byteOffset, column)
		}
	}
}

func TestVerticalSelectionKeepsTheTargetRowAtASoftBreak(t *testing.T) {
	const prefix = "中abc"
	const suffix = "👩🏽‍🚀e\u0301尾"
	editor := base.NewEditor(base.EditorConfig{Initial: "首aaa\n" + prefix + suffix})
	editor.SetCursor(text.Position{Line: 1, Byte: len(prefix + suffix)})
	scenes := scenetest.For(t)
	screen := grid.NewScreen(6, 3)
	check := func(row int, selected string) {
		t.Helper()
		scenes.Mount(editor).Draw(screen.Frame())
		if cursor := screen.Cursor(); !cursor.Visible || cursor.Pos != image.Pt(5, row) || editor.Selected() != selected {
			t.Fatalf("cursor %+v and selection %q, want column 5 on row %d and %q", cursor, editor.Selected(), row, selected)
		}
	}
	check(2, "")
	editor.Bindings().Handle(shift(input.Up))
	check(1, suffix)
	scenes.Focus(editor, false)
	scenes.Focus(editor, true)
	check(1, suffix)
	editor.Bindings().Handle(shift(input.Up))
	check(0, "\n"+prefix+suffix)
	editor.Bindings().Handle(shift(input.Down))
	check(1, suffix)
	editor.Bindings().Handle(shift(input.Down))
	check(2, "")
}

func TestDragToASoftBreakKeepsTheCaretWithThePointer(t *testing.T) {
	const prefix = "中abc"
	const emoji = "👩🏽‍🚀"
	editor := base.NewEditor(base.EditorConfig{Initial: prefix + emoji + "end"})
	fixture := scenetest.For(t).Mount(editor)
	screen := grid.NewScreen(6, 2)
	fixture.Draw(screen.Frame())
	fixture.Handle(click(2, 1))
	fixture.Handle(drag(5))
	fixture.Draw(screen.Frame())
	if cursor := screen.Cursor(); !cursor.Visible || cursor.Pos != image.Pt(5, 0) || editor.Selected() != emoji {
		t.Fatalf("drag to the right margin left cursor %+v and selected %q", cursor, editor.Selected())
	}
	editor.MoveDown()
	if editor.Cursor().Byte != len(editor.Text()) {
		t.Fatalf("down from the margin landed at %v", editor.Cursor())
	}
}

func TestSoftBreakPositionSurvivesSnapshotAndUndo(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{Initial: "中abc👩🏽‍🚀end"})
	fixture := scenetest.For(t).Mount(editor)
	screen := grid.NewScreen(6, 2)
	check := func(action string, want image.Point) {
		t.Helper()
		fixture.Draw(screen.Frame())
		if cursor := screen.Cursor(); !cursor.Visible || cursor.Pos != want {
			t.Fatalf("cursor after %s = %+v, want %v", action, cursor, want)
		}
	}

	margin := image.Pt(5, 0)
	fixture.Draw(screen.Frame())
	fixture.Handle(click(5, 0))
	fixture.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft, Pos: margin})
	saved := editor.Snapshot()
	editor.Clear()
	editor.Restore(saved)
	check("restore", margin)
	editor.SetCursor(text.Position{Byte: saved.Cursor.Byte})
	check("logical movement", image.Pt(0, 1))
	editor.SetCursor(saved.Cursor)
	check("cursor restore", margin)

	editor.Insert("x")
	editor.Undo()
	check("undo", margin)
	editor.Redo()
	check("redo", image.Pt(0, 1))
	editor.Undo()
	check("second undo", margin)
}

func TestVerticalSelectionCanReachAFullRowAfterNarrowing(t *testing.T) {
	const value = "中abcde👩🏽‍🚀fghij"
	editor := base.NewEditor(base.EditorConfig{Initial: value})
	editor.SetCursor(text.Position{Byte: len(value)})
	fixture := scenetest.For(t).Mount(editor)
	wide, narrow := grid.NewScreen(8, 3), grid.NewScreen(6, 3)
	fixture.Draw(wide.Frame())
	editor.Bindings().Handle(shift(input.Up))
	fixture.Draw(narrow.Frame())
	editor.Bindings().Handle(shift(input.Up))
	fixture.Draw(narrow.Frame())
	if cursor := narrow.Cursor(); !cursor.Visible || cursor.Pos != image.Pt(5, 0) || editor.Selected() != "de👩🏽‍🚀fghij" {
		t.Fatalf("after narrowing, cursor = %+v and selection = %q", cursor, editor.Selected())
	}

	fixture.Draw(wide.Frame())
	editor.Bindings().Handle(shift(input.Down))
	fixture.Draw(wide.Frame())
	if cursor := wide.Cursor(); !cursor.Visible || cursor.Pos != image.Pt(7, 1) || editor.Selected() != "" {
		t.Fatalf("after widening, cursor = %+v and selection = %q", cursor, editor.Selected())
	}
}

func TestSoftWrapHitSurvivesCursorAssignmentAndPeerEdits(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{Initial: "中abc界end\ntail"})
	peer := base.NewEditor(base.EditorConfig{Session: editor.Session()})
	fixture := scenetest.For(t).Mount(editor)
	screen := grid.NewScreen(6, 3)
	fixture.Draw(screen.Frame())
	check := func(action string) {
		t.Helper()
		fixture.Draw(screen.Frame())
		if cursor := screen.Cursor(); !cursor.Visible || cursor.Pos != image.Pt(5, 0) {
			t.Errorf("%s moved the cursor away from the hit: %+v", action, cursor)
		}
	}

	at, ok := editor.At(5, 0, 6)
	if !ok {
		t.Fatal("missed the margin of the first row")
	}
	editor.SetCursor(at)
	check("SetCursor")
	peer.SetCursor(text.Position{Line: 1})
	peer.Insert("x")
	check("edit on another line")
	peer.Undo()
	check("peer undo")
}

func TestSoftWrapSidesAreOneEditLocation(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{Initial: "中abc界end"})
	left, _ := editor.At(5, 0, 6)
	right, _ := editor.At(0, 1, 6)
	if left == right || left.Compare(right) != 0 {
		t.Fatalf("wrap sides = %+v and %+v", left, right)
	}
	editor.SetCursor(left)
	target := editor.Target()
	editor.Anchor()
	editor.SetCursor(right)
	if !target.Current(editor) {
		t.Fatal("changing affinity revoked a pending insertion at the same offset")
	}
	if _, _, selected := editor.Selection(); selected || editor.DeleteSelection() {
		t.Fatal("moving between two sides of one offset selected text")
	}
	editor.DeleteBack()
	if got := editor.Text(); got != "中ab界end" {
		t.Fatalf("backspace across wrap = %q", got)
	}
}

func TestEditorRejectsUnknownAffinityBeforeMovingOrRestoring(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{Initial: "unchanged"})
	before := editor.Cursor()
	invalid := text.Position{Affinity: 99}
	assertInvalidAffinity(t, func() { editor.SetCursor(invalid) })
	assertInvalidAffinity(t, func() { editor.Restore(base.EditorSnapshot{Cursor: invalid}) })
	if editor.Cursor() != before || editor.Text() != "unchanged" {
		t.Fatalf("rejected position changed the document to %q at %+v", editor.Text(), editor.Cursor())
	}
}
