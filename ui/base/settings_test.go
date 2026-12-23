package base_test

import (
	"context"
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestSettingsRoutesNavigationAndValueActions(t *testing.T) {
	settings := base.NewSettings(base.SettingsConfig[string]{})
	settings.SetItems([]string{"theme", "wrap"})
	var index int
	var item string
	var action keymap.Action
	settings.SetChange(func(_ context.Context, at int, current string, do keymap.Action) (scene.ActionResult[bool], error) {
		index, item, action = at, current, do
		return scene.ActionResult[bool]{State: scene.Applied, Value: true}, nil
	})

	if !settings.Bindings().Handle(input.Key{Code: input.Down}) || settings.Selected() != 1 {
		t.Fatalf("down selected %d, want row 1", settings.Selected())
	}
	if !settings.Bindings().Handle(input.Key{Code: input.Right}) {
		t.Fatal("right did not reach the selected setting")
	}
	if keys := settings.Bindings().Keys(base.Increase); len(keys) != 1 || keys[0].String() != "right" {
		t.Errorf("help for the working increase key = %v", keys)
	}
	if index != 1 || item != "wrap" || action != base.Increase {
		t.Fatalf("change = (%d, %q, %q), want selected row and increase", index, item, action)
	}
	if !settings.Bindings().Handle(input.Key{Code: input.Enter}) || action != base.Activate {
		t.Fatalf("enter produced %q, want activate", action)
	}
	if settings.Bindings().Handle(input.Key{Code: input.Esc}) {
		t.Fatal("an unbound key was consumed")
	}
}

func TestSettingsNavigationAndEditsCanShareAKeyPrefix(t *testing.T) {
	var keys keymap.Map
	g := input.Chord{Rune: 'g'}
	keys.Bind(base.SelectNext, g)
	keys.Bind(base.Increase, g, g)
	edited := -1
	settings := base.NewSettings(base.SettingsConfig[string]{
		Items: []string{"volume", "speed"}, Keys: &keys,
		Change: func(_ context.Context, at int, _ string, action keymap.Action) (scene.ActionResult[bool], error) {
			if action != base.Increase {
				t.Fatalf("unexpected action %v", action)
			}
			edited = at
			return scene.ActionResult[bool]{State: scene.Applied, Value: true}, nil
		},
	})
	root := semanticOwner(t, settings.Element())
	if !root.Handle(input.Key{Rune: 'g'}) || settings.Selected() != 0 || edited != -1 {
		t.Fatal("first chord committed the shorter navigation action")
	}
	if !root.Handle(input.Key{Rune: 'g'}) || settings.Selected() != 0 || edited != 0 {
		t.Fatalf("second chord selected %d and edited %d, want row zero edited", settings.Selected(), edited)
	}
}

func TestSettingsPointerSelectionUsesTheListCommittedWindow(t *testing.T) {
	scenes := scenetest.For(t)

	settings := base.NewSettings(base.SettingsConfig[int]{})
	settings.SetItems([]int{0, 1, 2, 3})
	// A nil row still publishes the list window: appearance is optional, pointer
	// geometry is behaviour.
	scenes.Paint(8, 2, settings)
	if !scenes.Mount(settings).Handle(input.Mouse{
		Pos: image.Pt(0, 1), Action: input.MouseDown, Button: input.ButtonLeft,
	}) {
		t.Fatal("press on a visible settings row was declined")
	}
	if settings.Selected() != 1 {
		t.Fatalf("press selected %d, want row 1", settings.Selected())
	}
}

func TestSettingsKeepsOneSceneIdentity(t *testing.T) {
	settings := base.NewSettings(base.SettingsConfig[string]{})
	first := settings.Element()
	root, err := scene.NewRoot(scene.RootConfig{Element: first})
	testcheck.NoError(t, err)
	t.Cleanup(root.Close)
	if element := settings.Element(); element != first || settings.Element() != first {
		t.Fatal("accessing the composite replaced its already mounted list identity")
	}
	candidate, err := root.Prepare(grid.NewSurface(12, 2).View())
	testcheck.NoError(t, err)
	candidate.Commit(1)
}
