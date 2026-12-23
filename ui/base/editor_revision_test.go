package base_test

import (
	"context"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestEditorRevisionDistinguishesHandlingFromChanging(t *testing.T) {
	editor := editorWith("draft")
	before := editor.Revision()

	if !editor.Bindings().Handle(input.Key{Code: input.Backspace}) {
		t.Fatal("backspace at the beginning was not handled")
	}
	if got := editor.Revision(); got != before {
		t.Fatalf("handled no-op advanced revision from %d to %d", before, got)
	}
	if !editor.Do(base.DeleteBack) {
		t.Fatal("known no-op action was not handled")
	}
	if got := editor.Revision(); got != before {
		t.Fatalf("known no-op action advanced revision from %d to %d", before, got)
	}

	// Text is authoritative even when the physical key was not Character. This is a
	// real terminal event shape and the reason consumers must observe the editor
	// rather than infer a change from Code.
	if !editor.Bindings().Handle(input.Key{Code: input.F1, Text: "x"}) {
		t.Fatal("key-provided text was not handled")
	}
	if got := editor.Revision(); got != before+1 {
		t.Fatalf("text insertion advanced revision to %d, want %d", got, before+1)
	}
}

func TestEveryEditorContentOperationAdvancesRevisionOnce(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setup  func(*base.Editor)
		change func(*base.Editor)
	}{
		{"set text", nil, func(e *base.Editor) { e.SetText("text") }},
		{"clear", func(e *base.Editor) { e.SetText("text") }, func(e *base.Editor) { e.Clear() }},
		{"insert", nil, func(e *base.Editor) { e.Insert("text") }},
		{"selection replacement", func(e *base.Editor) { e.SetText("old"); e.SelectAll() }, func(e *base.Editor) { e.Insert("new") }},
		{"replace", func(e *base.Editor) { e.SetText("old") }, func(e *base.Editor) { e.Replace(0, 0, 3, "new") }},
		{"rune", nil, func(e *base.Editor) { e.InsertRune('x') }},
		{"newline", nil, func(e *base.Editor) { e.Newline() }},
		{"backspace", func(e *base.Editor) { e.SetText("x") }, func(e *base.Editor) { e.DeleteBack() }},
		{"forward delete", func(e *base.Editor) { e.SetText("x"); e.SetCursor(text.Position{}) }, func(e *base.Editor) { e.DeleteForward() }},
		{"word delete", func(e *base.Editor) { e.SetText("a word") }, func(e *base.Editor) { e.DeleteWordBack() }},
		{"kill to end", func(e *base.Editor) { e.SetText("text"); e.SetCursor(text.Position{}) }, func(e *base.Editor) { e.KillToEnd() }},
		{"kill to start", func(e *base.Editor) { e.SetText("text") }, func(e *base.Editor) { e.KillToStart() }},
		{"selection delete", func(e *base.Editor) { e.SetText("text"); e.SelectAll() }, func(e *base.Editor) { e.DeleteSelection() }},
		{"paste event", nil, func(e *base.Editor) { scenetest.For(t).Mount(e).Handle(input.Paste{Text: "text"}) }},
		{"cut", func(e *base.Editor) {
			e.SetClipboard(&clip{})
			e.SetText("text")
			e.SelectAll()
		}, func(e *base.Editor) { _ = e.Cut() }},
		{"yank", func(e *base.Editor) {
			e.SetText("text")
			e.KillToStart()
		}, func(e *base.Editor) { e.Yank() }},
		{"yank pop", func(e *base.Editor) {
			e.SetText("one")
			e.KillToStart()
			e.SetText("two")
			e.KillToStart()
			e.Yank()
		}, func(e *base.Editor) { e.YankPop() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor := base.NewEditor(base.EditorConfig{})
			if tc.setup != nil {
				tc.setup(editor)
			}
			before := editor.Revision()
			tc.change(editor)
			if got := editor.Revision(); got != before+1 {
				t.Fatalf("revision = %d, want %d", got, before+1)
			}
		})
	}
}

func TestEditorRevisionIncludesElementsAndHistory(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})

	before := editor.Revision()
	element := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	if got := editor.Revision(); got != before+1 {
		t.Fatalf("element insertion revision = %d, want %d", got, before+1)
	}

	before = editor.Revision()
	if !editor.RemoveElement(element.ID) {
		t.Fatal("element was not removed")
	}
	if got := editor.Revision(); got != before+1 {
		t.Fatalf("element removal revision = %d, want %d", got, before+1)
	}

	before = editor.Revision()
	editor.Undo()
	if got := editor.Revision(); got != before+1 {
		t.Fatalf("undo revision = %d, want %d", got, before+1)
	}
	before = editor.Revision()
	editor.Redo()
	if got := editor.Revision(); got != before+1 {
		t.Fatalf("redo revision = %d, want %d", got, before+1)
	}
}

func TestEditorRevisionIgnoresNonContentOperationsAndNoOps(t *testing.T) {
	scenes := scenetest.For(t)

	for _, tc := range []struct {
		name string
		does func(*base.Editor)
	}{
		{"empty insert", func(e *base.Editor) { e.Insert("") }},
		{"empty clear", func(e *base.Editor) { e.Clear() }},
		{"same text", func(e *base.Editor) { e.SetText("") }},
		{"empty replace", func(e *base.Editor) { e.Replace(0, 0, 0, "") }},
		{"control character", func(e *base.Editor) { e.InsertRune('\x1b') }},
		{"single-line newline", func(e *base.Editor) { e.Newline() }},
		{"backspace", func(e *base.Editor) { e.DeleteBack() }},
		{"forward delete", func(e *base.Editor) { e.DeleteForward() }},
		{"word delete", func(e *base.Editor) { e.DeleteWordBack() }},
		{"kill to end", func(e *base.Editor) { e.KillToEnd() }},
		{"kill to start", func(e *base.Editor) { e.KillToStart() }},
		{"undo", func(e *base.Editor) { e.Undo() }},
		{"redo", func(e *base.Editor) { e.Redo() }},
		{"unknown element", func(e *base.Editor) { e.RemoveElement(base.ElementID{}) }},
		{"cursor", func(e *base.Editor) { e.SetCursor(text.Position{Line: 3, Byte: 8}) }},
		{"movement", func(e *base.Editor) { e.MoveRight() }},
		{"selection", func(e *base.Editor) { e.SelectAll() }},
		{"focus", func(e *base.Editor) { scenes.Focus(e, false) }},
		{"copy", func(e *base.Editor) { e.SetClipboard(&clip{}); _ = e.Copy() }},
		{"paste request", func(e *base.Editor) { e.SetClipboard(&clip{}); _ = e.Paste(context.Background(), func(error) {}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor := base.NewEditor(base.EditorConfig{})
			editor.SetSingleLine(true)
			before := editor.Revision()
			tc.does(editor)
			if got := editor.Revision(); got != before {
				t.Fatalf("revision = %d, want %d", got, before)
			}
		})
	}
}

func TestEditorRevisionIgnoresInteractionAndPresentationState(t *testing.T) {
	scenes := scenetest.For(t)

	clipboard := &clip{}
	editor := base.NewEditor(base.EditorConfig{Clipboard: clipboard})
	editor.SetText("first\nsecond\nthird")
	before := editor.Revision()

	editor.SetCursor(text.Position{})
	editor.Anchor()
	editor.MoveRight()
	editor.Scroll().By(1)
	scenes.Focus(editor, false)
	testcheck.NoError(t, editor.Copy())
	if clipboard.held != "f" {
		t.Fatalf("clipboard holds %q, want f", clipboard.held)
	}
	if got := editor.Revision(); got != before {
		t.Fatalf("interaction state advanced revision from %d to %d", before, got)
	}
}

func TestReplacingVisibleTextStillReportsElementChanges(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})

	before := editor.Revision()
	editor.SetText(editor.Text())
	if got := editor.Revision(); got != before+1 {
		t.Fatalf("dropping element identity advanced revision to %d, want %d", got, before+1)
	}
	if got := editor.Elements(); len(got) != 0 {
		t.Fatalf("SetText retained elements %+v", got)
	}
}

func TestReplacingASelectionWithTheSameTextDoesNotAdvanceRevision(t *testing.T) {
	editor := editorWith("same")
	editor.SelectAll()
	before := editor.Revision()

	editor.Insert("same")
	if got := editor.Revision(); got != before {
		t.Fatalf("equivalent replacement advanced revision from %d to %d", before, got)
	}
	if selected := editor.Selected(); selected != "" {
		t.Fatalf("replacement left %q selected", selected)
	}
}

func TestEquivalentTypingLeavesTheNextEditUndoable(t *testing.T) {
	editor := editorWith("hello")
	editor.Anchor()
	editor.MoveRight()
	before := editor.Revision()

	editor.InsertRune('h')
	if got := editor.Revision(); got != before {
		t.Fatalf("equivalent typing advanced revision from %d to %d", before, got)
	}
	editor.InsertRune('X')
	editor.Undo()
	if got := editor.Text(); got != "hello" {
		t.Fatalf("undo after equivalent typing restored %q, want hello", got)
	}
}

func TestHandledNoOpEditorActionsCloseTheTypingRun(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(*base.Editor)
	}{
		{"kill at end", func(e *base.Editor) { e.Do(base.KillToEnd) }},
		{"yank without a kill", func(e *base.Editor) { e.Do(base.Yank) }},
		{"yank-pop without a yank", func(e *base.Editor) { e.Do(base.YankPop) }},
		{"redo without an undone edit", func(e *base.Editor) { e.Do(base.Redo) }},
		{"cut without a selection", func(e *base.Editor) { e.Do(base.Cut) }},
		{"paste without a clipboard", func(e *base.Editor) { e.Do(base.Paste) }},
		{"newline in a single-line field", func(e *base.Editor) { e.Do(base.InsertNewline) }},
		{"handled control character", func(e *base.Editor) {
			e.Bindings().Handle(input.Key{Code: input.Character, Rune: '\x1b'})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor := base.NewEditor(base.EditorConfig{})
			editor.SetSingleLine(true)
			editor.InsertRune('x')
			tc.do(editor)
			editor.InsertRune('y')

			editor.Undo()
			if got := editor.Text(); got != "x" {
				t.Fatalf("undo after handled no-op restored %q, want x", got)
			}
		})
	}
}

func TestVerticalMovementClosesTheTypingRun(t *testing.T) {
	editor := editorWith("first\nsecond")
	editor.SetCursor(text.Position{Byte: len("first")})
	editor.InsertRune('x')
	editor.MoveDown()
	editor.InsertRune('y')

	editor.Undo()
	if got := editor.Text(); got != "firstx\nsecond" {
		t.Fatalf("undo after vertical movement restored %q, want only the later typing undone", got)
	}
}

func TestLosingFocusClosesTheTypingRun(t *testing.T) {
	scenes := scenetest.For(t)

	editor := base.NewEditor(base.EditorConfig{})
	editor.InsertRune('x')
	scenes.Focus(editor, false)
	scenes.Focus(editor, true)
	editor.InsertRune('y')

	editor.Undo()
	if got := editor.Text(); got != "x" {
		t.Fatalf("undo after a focus round trip restored %q, want only the later typing undone", got)
	}
}

func TestAHandledSingleLineNewlineClosesTheTypingRun(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	editor.SetSingleLine(true)
	editor.Bindings().Handle(input.Key{Code: input.Character, Rune: 'x'})
	if !editor.Do(base.InsertNewline) {
		t.Fatal("the known newline action was not handled")
	}
	editor.Bindings().Handle(input.Key{Code: input.Character, Rune: 'y'})

	editor.Undo()
	if got := editor.Text(); got != "x" {
		t.Fatalf("undo after a handled newline restored %q, want the preceding typing run", got)
	}
}

func TestSettingTheSamePlainTextDoesNotAdvanceRevisionOrAddHistory(t *testing.T) {
	editor := editorWith("same")
	before := editor.Revision()

	editor.SetText("same")
	if got := editor.Revision(); got != before {
		t.Fatalf("equivalent SetText advanced revision from %d to %d", before, got)
	}
	editor.Undo()
	if got := editor.Text(); got != "" {
		t.Fatalf("no-op SetText inserted an undo step before %q", got)
	}
}

func TestEmptyReplacementInsideAnElementIsANoOp(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	element := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	before := editor.Revision()

	editor.Replace(0, 3, 3, "")
	if got := editor.Revision(); got != before {
		t.Fatalf("empty replacement advanced revision from %d to %d", before, got)
	}
	got := editor.Elements()
	if len(got) != 1 || got[0].ID != element.ID {
		t.Fatalf("empty replacement disturbed element: %+v", got)
	}
}

func TestRevisionIsMonotonicAcrossCoalescedTypingAndHistory(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	for _, r := range "abc" {
		editor.InsertRune(r)
	}
	if got := editor.Revision(); got != 3 {
		t.Fatalf("three content changes produced revision %d", got)
	}

	editor.Undo()
	if got := editor.Revision(); got != 4 {
		t.Fatalf("undo restored an old revision: got %d, want 4", got)
	}
	if got := editor.Text(); got != "" {
		t.Fatalf("coalesced undo left %q", got)
	}

	editor.Redo()
	if got := editor.Revision(); got != 5 {
		t.Fatalf("redo restored an old revision: got %d, want 5", got)
	}
}

func TestExplicitInsertionHasItsOwnUndoStepBetweenTypingRuns(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	e.InsertRune('a')
	e.Insert("inserted")
	e.InsertRune('z')
	for _, want := range []string{"ainserted", "a", ""} {
		e.Undo()
		if got := e.Text(); got != want {
			t.Fatalf("undo restored %q, want %q", got, want)
		}
	}
}
