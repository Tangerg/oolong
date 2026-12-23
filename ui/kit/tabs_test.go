package kit_test

import (
	"image"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestTheStripSaysWhichPaneIsShowingAndAClickChangesIt(t *testing.T) {
	scenes := scenetest.For(t)

	tabs := kit.NewTabs(kit.TabsConfig{Behavior: base.TabsConfig{Items: []base.Tab{
		{Title: "logs", Content: scenes.Element(kit.Label{Text: "one"})},
		{Title: "files", Content: scenes.Element(kit.Label{Text: "two"})},
	}}, Scope: kit.Dark(kit.ASCII()).Scope()})
	gridtest.RequireRows(t, scenes.Paint(14, 4, tabs), []string{
		"logs..files...",
		"--------------",
		"one...........",
		"..............",
	})

	root := scenes.Mount(tabs)
	root.Handle(input.Mouse{Pos: image.Pt(7, 0), Action: input.MouseDown, Button: input.ButtonLeft})
	root.Handle(input.Mouse{Pos: image.Pt(7, 0), Action: input.MouseUp, Button: input.ButtonLeft})
	if tabs.Controller().Selected() != 1 {
		t.Fatalf("the pane showing is %d", tabs.Controller().Selected())
	}
	if root.Handle(input.Mouse{Pos: image.Pt(5, 0), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("the room between two names belongs to one of them")
	}
}

func TestNewTabsProvidesTheFinishedStripAndItsController(t *testing.T) {
	scenes := scenetest.For(t)

	tabs := kit.NewTabs(kit.TabsConfig{Behavior: base.TabsConfig{Items: []base.Tab{
		{Title: "logs", Content: scenes.Element(kit.Label{Text: "one"})},
		{Title: "files", Content: scenes.Element(kit.Label{Text: "two"})},
	}}, Scope: kit.Dark(kit.ASCII()).Scope()})
	if tabs.Controller() == nil || tabs.NoRule() {
		t.Fatal("the short constructor omitted its controller or finished default rule")
	}
	tabs.Controller().Select(1)
	if got := scenes.Paint(14, 4, tabs); !strings.Contains(strings.Join(got, "\n"), "two") {
		t.Fatalf("composed tabs drew %v", got)
	}
}
