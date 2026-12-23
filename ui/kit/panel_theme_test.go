package kit_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/kit"
)

// A panel used to keep a static copy of the palette in its box. Changing the
// application theme then restyled its content while its frame stayed behind.
func TestPanelFollowsItsApplicationTheme(t *testing.T) {
	scenes := scenetest.For(t)
	if kit.Dark(kit.Glyphs{}).Border == kit.Light(kit.Glyphs{}).Border {
		t.Fatal("the fixture needs palettes with distinct borders")
	}
	owner := kit.NewThemeOwner(kit.Dark(kit.Unicode()))
	panel := kit.NewPanel(kit.PanelConfig{Scope: owner.Scope()})
	root := scenes.Mount(panel)
	border := func() grid.Style {
		surface := grid.NewSurface(6, 3)
		root.Draw(surface.View())
		cell, _ := surface.CellAt(0, 1)
		return cell.Style
	}
	if got := border(); got != kit.Dark(kit.Glyphs{}).Border {
		t.Fatalf("border style = %+v, want the dark palette's", got)
	}
	owner.Set(kit.Light(kit.Unicode()))
	if got := border(); got != kit.Light(kit.Glyphs{}).Border {
		t.Fatalf("border style after a theme change = %+v, want the light palette's", got)
	}
}

func TestAPanelMakesRoomForTheFrameItsThemeDraws(t *testing.T) {
	owner := kit.NewThemeOwner(kit.Theme{})
	scenes := scenetest.For(t)
	panel := kit.NewPanel(kit.PanelConfig{Scope: owner.Scope(), Content: scenes.Element(kit.Label{Text: "body"})})
	gridtest.RequireRows(t, scenes.Paint(6, 1, panel), []string{"body.."})
	owner.Set(kit.Theme{Glyphs: kit.ASCII()})
	if got := panel.HeightForWidth(6); got != 3 {
		t.Fatalf("height = %d, want the content inside a frame", got)
	}
	gridtest.RequireRows(t, scenes.Paint(6, 3, panel), []string{"+----+", "|body|", "+----+"})
	panel.SetFrame(kit.Frame{Border: kit.NoBorder})
	if got := panel.HeightForWidth(6); got != 1 {
		t.Fatalf("height without lines = %d, want only the content", got)
	}
}

func TestPanelMarksItsBorderWhileTheKeyboardIsInside(t *testing.T) {
	theme := kit.Dark(kit.Unicode())
	if theme.Border == theme.Accent {
		t.Fatal("the fixture needs a palette whose border and accent differ")
	}
	focusable := func() scene.Element {
		return scene.NewElement(scene.ElementConfig{Focusable: func() bool { return true }})
	}
	content, elsewhere := focusable(), focusable()
	panel := kit.NewPanel(kit.PanelConfig{Scope: theme.Scope(), Content: content})
	rows := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{
		{Element: panel.Element(), Size: layout.Fixed(3)},
		{Element: elsewhere, Size: layout.Fixed(1)},
	}})
	root, err := scene.NewRoot(scene.RootConfig{Element: rows.Element()})
	testcheck.NoError(t, err)
	t.Cleanup(root.Close)
	var sequence uint64
	border := func() grid.Style {
		surface := grid.NewSurface(6, 4)
		candidate, err := root.Prepare(surface.View())
		testcheck.NoError(t, err)
		sequence++
		candidate.Commit(sequence)
		cell, _ := surface.CellAt(0, 1)
		return cell.Style
	}
	testcheck.NoError(t, elsewhere.RequestFocus())
	if got := border(); got != theme.Border {
		t.Fatalf("unfocused border = %+v, want the palette's border", got)
	}
	testcheck.NoError(t, content.RequestFocus())
	if got := border(); got != theme.Accent {
		t.Fatalf("focused border = %+v, want the palette's accent", got)
	}
}
