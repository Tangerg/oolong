package kit_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestDialogComposesPanelAndOneBehaviorOwner(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	body := base.NewEditor(base.EditorConfig{Initial: "body"})
	dialog := kit.NewDialog(kit.DialogConfig{Behavior: base.DialogConfig{Initial: true, Title: "Title", Content: body.Element()}, Glyphs: kit.ASCII(), Where: layout.Placement{Width: 16, Height: 5}})
	owner := dialog.Controller()
	if owner != dialog.Controller() || owner.Content() != dialog.Panel().Element() {
		t.Fatal("dialog appearance is not attached through its controller")
	}
	drawn := strings.Join(paintWidget(scenes, 20, 7, dialog), "\n")
	if !strings.Contains(drawn, "Title") || !strings.Contains(drawn, "body") {
		t.Fatalf("missing dialog composition: %s", drawn)
	}
	owner.SetTitle("New title")
	if !strings.Contains(strings.Join(paintWidget(scenes, 20, 7, dialog), "\n"), "New title") {
		t.Fatal("title paint read a stale duplicate")
	}
	root := scenes.Mount(dialog)
	root.Handle(input.Key{Rune: 'x'})
	if !strings.Contains(body.Text(), "x") {
		t.Fatal("keyboard did not reach dialog body")
	}
	root.Handle(input.Key{Code: input.Esc})
	if owner.Open() {
		t.Fatal("escape did not reach owner")
	}
}

func TestDialogCanReplaceItsPanelBodyWithoutAnotherRouter(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	first := base.NewEditor(base.EditorConfig{})
	second := base.NewEditor(base.EditorConfig{})
	dialog := kit.NewDialog(kit.DialogConfig{Behavior: base.DialogConfig{Initial: true, Content: first.Element()}})
	root := scenes.Mount(dialog)
	root.Draw(grid.NewSurface(20, 6).View())
	dialog.Panel().SetContent(second.Element())
	root.FlushNotifications()
	if first.Element().Alive() || !second.Element().Focused() {
		t.Fatal("panel replacement did not settle scene focus")
	}
}

func TestDialogWithNoBodyAndNoSpaceIsStillDrawable(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	dialog := kit.NewDialog(kit.DialogConfig{Behavior: base.DialogConfig{Initial: true}, Glyphs: kit.ASCII()})
	paintWidget(scenes, 1, 1, dialog)
	scenes.Mount(dialog).Draw(grid.NewSurface(0, 0).View())
}

func TestDialogPlacementUsesConfiguredRectangle(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	dialog := kit.NewDialog(kit.DialogConfig{Behavior: base.DialogConfig{Initial: true}, Glyphs: kit.ASCII(), Where: layout.Placement{Width: 4, Height: 3, Anchor: layout.Middle}})
	rows := paintWidget(scenes, 10, 7, dialog)
	if !strings.Contains(rows[2], "+--+") {
		t.Fatalf("centered rectangle: %v", rows)
	}
}

// spy is a body that records whether it was told it has the keyboard.
type spy struct{ focused bool }

func (s *spy) Draw(scene.Frame)        {}
func (s *spy) Focus(has bool)          { s.focused = has }
func (s *spy) Handle(input.Event) bool { return false }

func TestDialogPassesKeyboardOwnershipToItsContent(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	body := &spy{}
	dialog := kit.NewDialog(kit.DialogConfig{Behavior: base.DialogConfig{Initial: true, Title: "sure?", Content: scenes.Element(body)}, Scope: kit.Dark().Scope(), Glyphs: kit.ASCII()})
	root := scenes.Mount(dialog)
	if !body.focused {
		t.Fatal("dialog content did not gain focus")
	}
	dialog.Controller().Dismiss()
	root.FlushNotifications()
	if body.focused {
		t.Fatal("closed dialog content retained focus")
	}
}
