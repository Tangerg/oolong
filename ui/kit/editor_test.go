package kit_test

import (
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

// A skinned editor is one more view of a document another editor may also show.
// prompt is a fixed text before an editor, whatever glyphs its theme has.
func prompt(text string) func(kit.Glyphs) string { return func(kit.Glyphs) string { return text } }

func TestEditorSkinViewsASharedSession(t *testing.T) {
	session := base.NewEditSession(base.EditSessionConfig{Initial: "shared"})
	skinned := kit.NewEditor(kit.EditorConfig{Behavior: base.EditorConfig{Session: session}}).Controller()
	plain := base.NewEditor(base.EditorConfig{Session: session})
	plain.SetText("edited elsewhere")
	if skinned.Session() != session || skinned.Text() != "edited elsewhere" {
		t.Fatalf("skinned view = %q, want the shared document", skinned.Text())
	}
}

// The skin's controller is the one base.NewEditor builds from Behavior, so every
// behavior setting, including ones added later, starts as it would without a skin.
func TestEditorBehaviorIsTheBaseEditorConfiguration(t *testing.T) {
	behavior := base.EditorConfig{
		Initial: "secret", Mask: "*", MaxRows: 2, Placeholder: "type",
		Keys: base.DefaultEditorKeys(), CursorStyle: grid.CursorStyle{Shape: grid.CursorBar},
	}
	skinned := kit.NewEditor(kit.EditorConfig{Behavior: behavior, Scope: kit.Dark(kit.Glyphs{}).Scope()}).Controller()
	plain := base.NewEditor(behavior)
	if skinned.Text() != plain.Text() || skinned.Mask() != plain.Mask() || skinned.SingleLine() != plain.SingleLine() ||
		skinned.MaxRows() != plain.MaxRows() || skinned.Placeholder() != plain.Placeholder() ||
		skinned.Bindings().Map() != plain.Bindings().Map() || skinned.CursorStyle() != plain.CursorStyle() || skinned.Revision() != plain.Revision() {
		t.Fatal("the skin configured its controller differently from base.NewEditor")
	}
	skinned.Undo()
	if skinned.Text() != "secret" {
		t.Fatal("the initial text was undoable")
	}
}

// TestTheEditorShowsASelection. Behaviour with no appearance is the arrangement
// between the two packages; a selection nobody can see is not that arrangement, it is
// a feature half finished.
func TestTheEditorShowsASelection(t *testing.T) {
	scenes := scenetest.For(t)

	th := kit.Dark(kit.Glyphs{})
	c := kit.NewEditor(kit.EditorConfig{Scope: th.Scope(), Prompt: prompt("> ")})
	c.Controller().SetText("hello world")
	c.Controller().SetCursor(text.Position{})
	for range 5 {
		scenes.Mount(c).Handle(input.Key{Code: input.Right, Mods: input.Shift})
	}

	s := grid.NewSurface(30, 3)
	scenes.Mount(c).Draw(s.View())

	marked := 0
	for y := range 3 {
		for x := range 30 {
			if cell := gridtest.CellAt(s.View(), x, y); cell.Style == th.Text.Merge(th.Selection) {
				marked++
			}
		}
	}
	if marked != 5 {
		t.Errorf("%d cells are marked, want the five selected", marked)
	}
}

// TestTheEditorCanBeClickedInto. The field learned the mouse; an editor that did
// not pass it on would leave the default widget unable to do the first thing anybody
// tries.
func TestTheEditorCanBeClickedInto(t *testing.T) {
	scenes := scenetest.For(t)

	c := kit.NewEditor(kit.EditorConfig{Scope: kit.Dark(kit.Glyphs{}).Scope(), Prompt: prompt("> ")})
	c.Controller().SetText("hello world")
	c.Controller().SetCursor(text.Position{})

	s := grid.NewSurface(30, 3)
	scenes.Mount(c).Draw(s.View())

	// Column 8 on screen is column 6 of the field, because the marker takes two.
	if !scenes.Mount(c).Handle(input.Mouse{Pos: image.Pt(8, 0), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("the editor ignored a click")
	}
	if col := c.Controller().Cursor().Byte; col != 6 {
		t.Errorf("the cursor is at %d, want 6 — the marker's width was not taken off", col)
	}
}

func TestTheEditorIgnoresAClickBeforeItHasBeenDrawn(t *testing.T) {
	scenes := scenetest.For(t)

	// A click is about a frame, and there has not been one.
	c := kit.NewEditor(kit.EditorConfig{Scope: kit.Dark(kit.Glyphs{}).Scope()})
	c.Controller().SetText("hello")
	if scenes.Mount(c).Handle(input.Mouse{Pos: image.Pt(2, 0), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Error("it answered a click about a frame that was never drawn")
	}
}
