package kit_test

import (
	"context"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestInputStandaloneUsesOneOwnerForAXKeysAndLiveTheme(t *testing.T) {
	scenes := scenetest.For(t)

	owner := kit.NewThemeOwner(kit.Dark(kit.Glyphs{}))
	field := kit.NewInput(kit.InputConfig{Behavior: base.TextConfig{Key: "project.name", Label: "Name", Initial: "初始"}, Scope: owner.Scope()})
	if field.Element() != field.Controller().Element() {
		t.Fatal("input skin allocated a second behaviour identity")
	}
	root := scenes.Mount(field)
	surface := grid.NewSurface(12, 2)
	root.Draw(surface.View())
	observation, err := root.Observe(scene.Query{})
	if err != nil || len(observation.Nodes) != 1 || observation.Nodes[0].Key != "project.name" || observation.Nodes[0].Name != "Name" {
		t.Fatalf("input semantics=%v err=%v", observation, err)
	}
	result, err := root.Invoke(context.Background(), field.Element().Target(), scene.ActionFill, "你好")
	if err != nil || result.State != scene.Applied || field.Controller().Text() != "你好" {
		t.Fatalf("AX result=%v err=%v", result, err)
	}
	root.Handle(input.Key{Code: input.End})
	root.Handle(input.Key{Rune: '!'})
	if field.Controller().Text() != "你好!" {
		t.Fatal("keyboard did not edit the AX-filled document")
	}
	wake := root.Changes()
	owner.Set(kit.Light(kit.Glyphs{}))
	select {
	case <-wake:
	default:
		t.Fatal("theme did not invalidate standalone input")
	}
	root.Draw(surface.View())
	if gridtest.CellAt(surface, 0, 1).Style.FG != kit.Light(kit.Glyphs{}).Text.FG {
		t.Fatal("input retained stale palette")
	}
}

func TestInputControllerAsFormFieldUsesTheFormsExplicitPresentation(t *testing.T) {
	scenes := scenetest.For(t)

	red := grid.Style{FG: grid.RGBColor(255, 0, 0)}
	input := kit.NewInput(kit.InputConfig{Behavior: base.TextConfig{Initial: "shared"}, Scope: kit.Theme{}.Scope().With(kit.ThemeOverride{Text: &red})})
	form := kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Fields: []base.Field{input.Controller()}}, Scope: kit.Light(kit.Glyphs{}).Scope()})
	surface := grid.NewSurface(12, 1)
	scenes.Mount(form).Draw(surface.View())
	if form.Controller().Fields()[0] != input.Controller() || input.Controller().Text() != "shared" {
		t.Fatal("form introduced another text owner")
	}
	if gridtest.CellAt(surface, 0, 0).Style.FG != kit.Light(kit.Glyphs{}).Text.FG {
		t.Fatal("standalone override competed with Form's field presentation slot")
	}
}
