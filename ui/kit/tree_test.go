package kit_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestATreeIsDrawnAsFarInAsItIsDeep(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	tree := base.NewTree(base.TreeConfig[string]{Nodes: []base.Node[string]{
		{Item: "core", Children: []base.Node[string]{{Item: "grid"}}},
		{Item: "README"},
	}})
	tree.Open(0)
	view := kit.NewTree(kit.TreeConfig[string]{
		Behavior: base.TreeConfig[string]{Nodes: tree.Nodes()}, Scope: kit.Dark().Scope(), Glyphs: kit.ASCII(),
		Text: func(s string) string { return s },
	})
	view.Controller().Open(0)
	// A leaf starts in the same column as a branch — the mark is a blank as wide as
	// one — so a tree of files does not read as a tree of two different things.
	equalRows(t, paintWidget(scenes, 12, 3, view), []string{
		"-.core......",
		".. .grid....",
		" .README....",
	})
}

// Unequal turn marks used to pad leaves to the closed mark only, so an open
// branch's text started further right than its siblings'.
func TestATreeAlignsTextAcrossTurnMarksOfDifferentWidths(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	tree := base.NewTree(base.TreeConfig[string]{Nodes: []base.Node[string]{
		{Item: "core", Children: []base.Node[string]{{Item: "grid"}}},
		{Item: "docs", Children: []base.Node[string]{{Item: "guide"}}},
		{Item: "README"},
	}})
	glyphs := kit.ASCII()
	glyphs.Expanded, glyphs.Collapsed = "[-]", "+"
	view := kit.NewTree(kit.TreeConfig[string]{
		Behavior: base.TreeConfig[string]{Nodes: tree.Nodes()}, Scope: kit.Dark().Scope(), Glyphs: glyphs, Indent: 4,
		Text: func(s string) string { return s },
	})
	view.Controller().Open(0)
	equalRows(t, paintWidget(scenes, 14, 4, view), []string{
		"[-].core......",
		"....   .grid..",
		"+  .docs......",
		"   .README....",
	})
}

func TestATreeIndentsByTheWidthItWasGiven(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// Two columns is what the zero value means, not a floor under every width below
	// it: a caller who asked for one column meant one.
	tree := base.NewTree(base.TreeConfig[string]{Nodes: []base.Node[string]{
		{Item: "core", Children: []base.Node[string]{{Item: "grid"}}},
	}})
	tree.Open(0)
	view := kit.NewTree(kit.TreeConfig[string]{
		Behavior: base.TreeConfig[string]{Nodes: tree.Nodes()}, Scope: kit.Dark().Scope(), Indent: 1,
		Text: func(s string) string { return s },
	})
	view.Controller().Open(0)
	equalRows(t, paintWidget(scenes, 12, 2, view), []string{
		"core........",
		".grid.......",
	})
}

func TestADressedTreeDoesNotReplaceTheControllersRenderer(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	called := 0
	dressed := kit.NewTree(kit.TreeConfig[string]{Behavior: base.TreeConfig[string]{Nodes: []base.Node[string]{{Item: "root"}}}, Text: func(item string) string { return item }})
	controller := dressed.Controller()
	controller.SetRow(func(grid.View, int, base.Shown[string], bool) { called++ })
	draw := dressed.Draw
	controller.Element().SetPaint(func(frame scene.Frame) { draw(frame) })
	paintWidget(scenes, 8, 1, dressed)
	if called != 0 {
		t.Fatal("skin used the controller's independent renderer")
	}
	draw = controller.Draw
	paintWidget(scenes, 8, 1, dressed)
	if called != 1 {
		t.Fatal("skin overwrote the controller's renderer")
	}
}
