package base_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

// Backspace at the start of the document is a handled no-op. It used to leave
// the typing run open, so the next character joined the edits before it and one
// Undo restored text the user had already deleted.
func TestBackspaceAtTheStartClosesTheTypingRun(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	editor.SetText("hello")
	editor.SetCursor(text.Position{Byte: 2})
	editor.InsertRune('x')
	for range 4 {
		editor.DeleteBack()
	}
	editor.InsertRune('y')
	if got := editor.Text(); got != "yllo" {
		t.Fatalf("text = %q", got)
	}
	editor.Undo()
	if got := editor.Text(); got != "llo" {
		t.Fatalf("undo restored %q, want only the character typed after the no-op removed", got)
	}
}

func TestPastingOnlyFilteredBytesKeepsTheSelection(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{Initial: "unsent"})
	e.SelectAll()
	before := e.Revision()
	scenetest.For(t).Mount(e).Handle(input.Paste{Text: "\x00\x1b"})
	if e.Text() != "unsent" || e.Selected() != "unsent" || e.Revision() != before {
		t.Fatalf("filtered insertion changed text %q, selection %q or revision %d", e.Text(), e.Selected(), e.Revision())
	}
}
