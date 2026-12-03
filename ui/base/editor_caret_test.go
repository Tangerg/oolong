package base_test

import (
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestCursorBoundsAreSettledAtAssignmentAndPeerEdits(t *testing.T) {
	var e base.Editor
	e.SetCursor(base.Caret{Line: 10, Byte: 30})
	if got := e.Cursor(); got != (base.Caret{}) {
		t.Fatalf("empty document cursor = %v", got)
	}
	peer := base.NewEditor(base.EditorConfig{Session: e.Session()})
	peer.SetText("a\n界z")
	for _, tc := range []struct{ input, want base.Caret }{
		{base.Caret{Line: -1, Byte: 20}, base.Caret{Byte: 1}},
		{base.Caret{Line: 10, Byte: 2}, base.Caret{Line: 1}},
		{base.Caret{Line: 10, Byte: 20}, base.Caret{Line: 1, Byte: 4}},
	} {
		e.SetCursor(tc.input)
		if got := e.Cursor(); got != tc.want {
			t.Fatalf("SetCursor(%v) = %v, want %v", tc.input, got, tc.want)
		}
	}
	peer.SetText("x")
	if got := e.Cursor(); got != (base.Caret{Byte: 1}) {
		t.Fatalf("cursor after peer edit = %v", got)
	}
	e.DeleteBack()
	if e.Text() != "" || e.Cursor() != (base.Caret{}) {
		t.Fatalf("delete after peer edit: %q at %v", e.Text(), e.Cursor())
	}
}

func TestEditorFullRowsKeepTheInsertionCaretVisible(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	for _, value := range []string{"abcd", "abcdefgh", "界界", "a\u0301bcd"} {
		t.Run(value, func(t *testing.T) {
			editor := &base.Editor{}
			editor.SetText(value)
			editor.SetCursor(base.Caret{Byte: len(value)})
			fixture := scenes.Mount(editor)
			t.Cleanup(fixture.Root.Close)
			screen := grid.NewScreen(4, 1)
			fixture.Draw(screen.Frame())
			if cursor := screen.Cursor(); !cursor.Visible || cursor.Pos != image.Pt(0, 0) {
				t.Fatalf("full-row insertion cursor = %+v", cursor)
			}
			if at, ok := editor.At(0, 0, 4); !ok || at != (base.Caret{Byte: len(value)}) {
				t.Fatalf("scrolled insertion row hit = %+v, %t", at, ok)
			}
			editor.MoveUp()
			above := editor.Cursor().Byte
			if above >= len(value) {
				t.Fatal("up did not leave the insertion row")
			}
			editor.MoveDown()
			if line, column := editor.Cursor().Line, editor.Cursor().Byte; line != 0 || column != len(value) {
				t.Fatalf("down missed insertion row: (%d, %d)", line, column)
			}
			screen = grid.NewScreen(5, 4)
			fixture.Draw(screen.Frame())
			if cursor := screen.Cursor(); !cursor.Visible || cursor.Pos.X >= 5 || cursor.Pos.Y >= editor.HeightForWidth(5) {
				t.Fatalf("resized insertion cursor = %+v", cursor)
			}
		})
	}
}
