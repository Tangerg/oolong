package base

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func BenchmarkEditorInsertAndBackspace(b *testing.B) {
	b.Run("line", func(b *testing.B) {
		var editor Editor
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
		var editor Editor
		editor.SetText(strings.Repeat("a line of text\n", 1024))
		editor.SetCursor(Caret{Line: 512, Byte: 2})
		scenes := scenetest.For(b)
		scenes.Mount(&editor).Draw(grid.NewSurface(80, 24).View())
		b.ReportAllocs()
		for b.Loop() {
			editor.InsertRune('x')
			editor.DeleteBack()
		}
	})
}

func BenchmarkEditorCursorOnLongLine(b *testing.B) {
	var editor Editor
	editor.SetText(strings.Repeat("a", 10_000))
	b.ReportAllocs()
	for b.Loop() {
		editor.SetCursor(Caret{Byte: 5_000})
		editor.MoveRight()
	}
}

func BenchmarkEditorMultilineUndoRedo(b *testing.B) {
	for _, name := range []string{"before-frame", "presented"} {
		b.Run(name, func(b *testing.B) {
			var editor Editor
			editor.SetText(strings.Repeat("a line of text\n", 1024))
			editor.SetCursor(Caret{Line: 512, Byte: 2})
			editor.InsertElement(1, "notes.md")
			if name == "presented" {
				scenes := scenetest.For(b)
				scenes.Mount(&editor).Draw(grid.NewSurface(80, 24).View())
			}
			b.ReportAllocs()
			for b.Loop() {
				editor.Undo()
				editor.Redo()
			}
		})
	}
}
