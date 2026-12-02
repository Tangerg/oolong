package kit_test

import (
	"image"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestTheStripSaysWhichPaneIsShowingAndAPressChangesIt(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	tabs := kit.NewTabs(kit.TabsConfig{Behavior: base.TabsConfig{Items: []base.Tab{
		{Title: "logs", Content: scenes.Element(kit.Label{Text: "one"})},
		{Title: "files", Content: scenes.Element(kit.Label{Text: "two"})},
	}}, Scope: kit.Dark().Scope(), Glyphs: kit.ASCII()})
	equalRows(t, paintWidget(scenes, 14, 4, tabs), []string{
		"logs..files...",
		"--------------",
		"one...........",
		"..............",
	})

	// A press on a name selects it; a press below the strip belongs to the pane, in
	// the pane's own coordinates.
	if !scenes.Mount(tabs).Handle(input.Mouse{Pos: image.Pt(7, 0), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("a press on a name did nothing")
	}
	if tabs.Controller().Selected() != 1 {
		t.Fatalf("the pane showing is %d", tabs.Controller().Selected())
	}
	if scenes.Mount(tabs).Handle(input.Mouse{Pos: image.Pt(5, 0), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("the room between two names belongs to one of them")
	}
}

func TestNewTabsProvidesTheFinishedStripAndItsController(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	tabs := kit.NewTabs(kit.TabsConfig{Behavior: base.TabsConfig{Items: []base.Tab{
		{Title: "logs", Content: scenes.Element(kit.Label{Text: "one"})},
		{Title: "files", Content: scenes.Element(kit.Label{Text: "two"})},
	}}, Scope: kit.Dark().Scope(), Glyphs: kit.ASCII()})
	if tabs.Controller() == nil || tabs.Rule() == "" {
		t.Fatal("the short constructor omitted its controller or finished default rule")
	}
	tabs.Controller().Select(1)
	if got := paintWidget(scenes, 14, 4, tabs); !strings.Contains(strings.Join(got, "\n"), "two") {
		t.Fatalf("composed tabs drew %v", got)
	}
}
