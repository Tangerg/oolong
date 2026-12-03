package base

import (
	"strings"
	"testing"
)

func BenchmarkEditorInsertAndBackspace(b *testing.B) {
	var editor Editor
	editor.SetText(strings.Repeat("a", 160))
	b.ReportAllocs()
	for b.Loop() {
		editor.InsertRune('x')
		editor.DeleteBack()
	}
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
	var editor Editor
	editor.SetText(strings.Repeat("a line of text\n", 1024))
	editor.SetCursor(Caret{Line: 512, Byte: 2})
	editor.InsertElement(1, "notes.md")
	b.ReportAllocs()
	for b.Loop() {
		editor.Undo()
		editor.Redo()
	}
}
