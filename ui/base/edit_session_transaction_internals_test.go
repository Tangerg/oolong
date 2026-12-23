package base

import (
	"runtime"
	"testing"
	"weak"
)

func TestEditSessionResetRegistersOnlyRealViews(t *testing.T) {
	session := NewEditSession(EditSessionConfig{})
	for _, value := range []string{"first\r\nsecond", "replacement", "replacement"} {
		session.Reset(value)
		if live := session.views.Live(); len(live) != 0 {
			t.Fatalf("reset registered %d views without an editor", len(live))
		}
	}
	view := NewEditor(EditorConfig{Session: session})
	session.Reset("next")
	if live := session.views.Live(); len(live) != 1 || live[0] != view {
		t.Fatal("reset changed the set of document views")
	}
	view.Undo()
	if session.Text() != "next" {
		t.Fatalf("reset left undo history: %q", session.Text())
	}
}

func TestRetainedDocumentReleasesItsOriginalEditor(t *testing.T) {
	for _, create := range []func() *Editor{
		func() *Editor { return NewEditor(EditorConfig{}) },
		func() *Editor { return NewEditor(EditorConfig{Initial: "draft"}) },
	} {
		session, reference := func() (*EditSession, weak.Pointer[Editor]) {
			editor := create()
			editor.Element()
			editor.SetText("saved")
			return editor.Session(), weak.Make(editor)
		}()
		runtime.GC()
		if reference.Value() != nil {
			t.Error("keeping a document retained the editor and its scene")
		}
		peer := NewEditor(EditorConfig{Session: session})
		peer.SetText("continued")
		if session.Text() != "continued" {
			t.Fatal("new view could not edit the retained document")
		}
		peer.Undo()
		if session.Text() != "saved" {
			t.Fatal("new view could not undo its change on the retained document")
		}
	}
}
