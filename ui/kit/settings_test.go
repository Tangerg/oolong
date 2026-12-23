package kit_test

import (
	"context"
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestSettingsComposeASelectableFittedValueList(t *testing.T) {
	scenes := scenetest.For(t)

	values := map[string]string{"theme": "dark", "wrap": "on"}
	settings := kit.NewSettings(kit.SettingsConfig[string]{
		Behavior: base.ListConfig[string]{
			Items: []string{"theme", "wrap"}, Text: func(name string) string { return name },
			Act: func(_ context.Context, name string, action keymap.Action) (scene.ActionState, error) {
				if action != base.Increase {
					return scene.Unchanged, scene.ErrUnavailable
				}
				values[name] = "off"
				return scene.Applied, nil
			},
		},
		Value: func(name string) string { return values[name] },
	})

	gridtest.RequireRows(t, scenes.Paint(16, 2, settings), []string{
		"theme.......dark",
		"wrap..........on",
	})
	root := scenes.Mount(settings)
	root.Handle(input.Key{Code: input.Down})
	scenes.Paint(16, 2, settings)
	if !root.Handle(input.Key{Code: input.Right}) || values["wrap"] != "off" {
		t.Fatalf("right left values %v, want the selected value changed", values)
	}
	gridtest.RequireRows(t, scenes.Paint(16, 2, settings), []string{
		"theme.......dark",
		"wrap.........off",
	})
	// Automation is offered the adjustments the keys make.
	observed, err := root.Observe(scene.Query{Root: settings.Element().Target()})
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []scene.ActionID{scene.ActionActivate, scene.ActionIncrement, scene.ActionDecrement} {
		if !slices.ContainsFunc(observed.Nodes[0].Actions, func(offered scene.ActionDescription) bool { return offered.ID == action }) {
			t.Errorf("a settings list does not offer %q", action)
		}
	}
}

func TestSettingsShowDomainFailuresOutsideSelectableRows(t *testing.T) {
	scenes := scenetest.For(t)
	problem := errors.New("save failed")
	outcome := problem
	settings := kit.NewSettings(kit.SettingsConfig[string]{
		Behavior: base.ListConfig[string]{
			Items: []string{"theme", "wrap"}, Text: func(value string) string { return value },
			Act: func(context.Context, string, keymap.Action) (scene.ActionState, error) { return scene.Started, outcome },
		},
	})
	fixture := scenes.Mount(settings)
	scenes.Paint(16, 3, settings)
	if !fixture.Handle(input.Key{Code: input.Right}) || !errors.Is(settings.Controller().Error(), problem) {
		t.Fatal("setting failure was not retained by its controller")
	}
	if height := settings.HeightForWidth(16); height != 3 {
		t.Fatalf("settings measured %d rows, want two choices and feedback", height)
	}
	gridtest.RequireRows(t, scenes.Paint(16, 3, settings), []string{
		"theme...........", "wrap............", "save failed.....",
	})
	if fixture.Handle(input.Mouse{Pos: image.Pt(0, 2), Action: input.MouseDown, Button: input.ButtonLeft}) || settings.Controller().Selected() != 0 {
		t.Fatal("feedback row changed list selection")
	}
	outcome = nil
	if !fixture.Handle(input.Key{Code: input.Right}) || settings.HeightForWidth(16) != 2 || settings.Controller().Error() != nil {
		t.Fatal("successful retry did not clear the feedback row")
	}
}

func TestSettingsRefuseARowPainterTheyWouldNotUse(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("a row painter was accepted and ignored")
		}
	}()
	kit.NewSettings(kit.SettingsConfig[string]{Behavior: base.ListConfig[string]{Row: func(base.RowView, base.Row[string]) {}}})
}
