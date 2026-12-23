package base

import (
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func BenchmarkEditorInsertAndBackspace(b *testing.B) {
	b.Run("line", func(b *testing.B) {
		editor := NewEditor(EditorConfig{})
		editor.SetText(strings.Repeat("a", 160))
		b.ReportAllocs()
		for b.Loop() {
			editor.InsertRune('x')
			editor.DeleteBack()
		}
	})
	// Typing in the middle of a long document that is on screen: each keystroke
	// must cost what it changed, not the document.
	b.Run("presented-document", func(b *testing.B) {
		editor := NewEditor(EditorConfig{})
		editor.SetText(strings.Repeat("a line of text\n", 1024))
		editor.SetCursor(text.Position{Line: 512, Byte: 2})
		scenes := scenetest.For(b)
		scenes.Mount(editor).Draw(grid.NewSurface(80, 24).View())
		b.ReportAllocs()
		for b.Loop() {
			editor.InsertRune('x')
			editor.DeleteBack()
		}
	})
}

func BenchmarkEditorCursorOnLongLine(b *testing.B) {
	for _, tc := range []struct{ name, atom string }{
		{"ASCII", "a"}, {"CJK", "界"}, {"emoji", "👩‍💻"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			editor := NewEditor(EditorConfig{})
			editor.SetText(strings.Repeat(tc.atom, 10_000))
			at := 5_000 * len(tc.atom)
			b.ReportAllocs()
			for b.Loop() {
				editor.SetCursor(text.Position{Byte: at})
				editor.MoveRight()
			}
			if editor.Cursor().Byte != at+len(tc.atom) {
				b.Fatal("cursor did not step one grapheme")
			}
		})
	}
}

func BenchmarkEditorReplaceInsideCluster(b *testing.B) {
	const atom = "👩‍💻"
	const at = 5000 * len(atom)
	editor := NewEditor(EditorConfig{})
	editor.SetText(strings.Repeat(atom, 10000))
	b.ReportAllocs()
	for b.Loop() {
		editor.Replace(0, at+1, at+2, "x")
		editor.Undo()
	}
	if got := editor.Text(); got != strings.Repeat(atom, 10000) {
		b.Fatal("undo did not restore the complete cluster")
	}
}

func BenchmarkEditorMultilineUndoRedo(b *testing.B) {
	for _, name := range []string{"before-frame", "presented"} {
		b.Run(name, func(b *testing.B) {
			editor := NewEditor(EditorConfig{})
			editor.SetText(strings.Repeat("a line of text\n", 1024))
			editor.SetCursor(text.Position{Line: 512, Byte: 2})
			editor.InsertElement(ElementSpec{SpaceAfter: true, Kind: 1, Text: "notes.md"})
			if name == "presented" {
				scenes := scenetest.For(b)
				scenes.Mount(editor).Draw(grid.NewSurface(80, 24).View())
			}
			b.ReportAllocs()
			for b.Loop() {
				editor.Undo()
				editor.Redo()
			}
		})
	}
}

func BenchmarkEditorSelectedFrame(b *testing.B) {
	for _, rows := range []int{24, 10_000, 100_000} {
		b.Run(strconv.Itoa(rows), func(b *testing.B) {
			mark := grid.Style{Attr: grid.Reverse}
			editor := NewEditor(EditorConfig{
				Initial: strings.Repeat("hello 世界\n", rows-1) + "last",
				Look:    Look{Selection: mark},
			})
			editor.SelectAll()
			root := scenetest.For(b).Mount(editor)
			screen := grid.NewScreen(80, 24)
			view := screen.Frame()
			root.Draw(view)
			b.ReportAllocs()
			for b.Loop() {
				view = screen.Frame()
				root.Draw(view)
			}
			if cell := gridtest.CellAt(view, 3, 23); cell.Content() != "t" || cell.Style != mark {
				b.Fatalf("last selected cell = %+v", cell)
			}
		})
	}
}
