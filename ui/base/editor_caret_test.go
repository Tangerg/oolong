package base_test

import (
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestCursorBoundsAreSettledAtAssignmentAndPeerEdits(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	e.SetCursor(text.Position{Line: 10, Byte: 30})
	if got := e.Cursor(); got != (text.Position{}) {
		t.Fatalf("empty document cursor = %v", got)
	}
	peer := base.NewEditor(base.EditorConfig{Session: e.Session()})
	peer.SetText("a\n界z")
	for _, tc := range []struct{ input, want text.Position }{
		{text.Position{Line: -1, Byte: 20}, text.Position{Byte: 1}},
		{text.Position{Line: 10, Byte: 2}, text.Position{Line: 1}},
		{text.Position{Line: 10, Byte: 20}, text.Position{Line: 1, Byte: 4}},
	} {
		e.SetCursor(tc.input)
		if got := e.Cursor(); got != tc.want {
			t.Fatalf("SetCursor(%v) = %v, want %v", tc.input, got, tc.want)
		}
	}
	peer.SetText("x")
	if got := e.Cursor(); got != (text.Position{Byte: 1}) {
		t.Fatalf("cursor after peer edit = %v", got)
	}
	e.DeleteBack()
	if e.Text() != "" || e.Cursor() != (text.Position{}) {
		t.Fatalf("delete after peer edit: %q at %v", e.Text(), e.Cursor())
	}
}

func TestEditorFullRowsKeepTheInsertionCaretVisible(t *testing.T) {
	scenes := scenetest.For(t)

	for _, value := range []string{"abcd", "abcdefgh", "界界", "a\u0301bcd"} {
		t.Run(value, func(t *testing.T) {
			editor := base.NewEditor(base.EditorConfig{})
			editor.SetText(value)
			editor.SetCursor(text.Position{Byte: len(value)})
			fixture := scenes.Mount(editor)
			t.Cleanup(fixture.Root.Close)
			screen := grid.NewScreen(4, 1)
			fixture.Draw(screen.Frame())
			if cursor := screen.Cursor(); !cursor.Visible || cursor.Pos != image.Pt(0, 0) {
				t.Fatalf("full-row insertion cursor = %+v", cursor)
			}
			if at, ok := editor.At(0, 0, 4); !ok || at != (text.Position{Byte: len(value)}) {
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
