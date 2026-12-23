package kit_test

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestAppearanceChangesRespectTheSceneTransaction(t *testing.T) {
	panel := kit.NewPanel(kit.PanelConfig{})
	dialog := kit.NewDialog(kit.DialogConfig{})
	editor := kit.NewEditor(kit.EditorConfig{})
	settings := kit.NewSettings(kit.SettingsConfig[int]{Behavior: base.SettingsConfig[int]{Items: []int{1}}})
	slider := kit.NewSlider(kit.SliderConfig{Behavior: base.SliderConfig{Minimum: 0, Maximum: 10}})
	tabs := kit.NewTabs(kit.TabsConfig{})
	tree := kit.NewTree(kit.TreeConfig[int]{})

	for _, tc := range []struct {
		name    string
		element scene.Element
		change  func()
		state   func() any
	}{
		{"panel frame", panel.Element(), func() { panel.SetFrame(kit.Frame{Title: "changed"}) }, func() any { return panel.Frame() }},
		{"dialog placement", dialog.Element(), func() { dialog.SetWhere(layout.Placement{Anchor: layout.BottomRight}) }, func() any { return dialog.Where() }},
		{"editor prompt", editor.Element(), func() { editor.SetPrompt(prompt("ask")) }, func() any { return editor.Prompt() == nil }},
		{"editor hints", editor.Element(), func() { editor.SetHints([]keymap.Action{base.Yank}) }, func() any { return editor.Hints() }},
		{"settings width", settings.Element(), func() { settings.SetValueWidth(4) }, func() any { return settings.ValueWidth() }},
		{"slider format", slider.Element(), func() { slider.SetFormat(strconv.Itoa) }, func() any { return slider.Format() == nil }},
		{"tabs rule", tabs.Element(), func() { tabs.SetNoRule(true) }, func() any { return tabs.NoRule() }},
		{"tree indent", tree.Element(), func() { tree.SetIndent(4) }, func() any { return tree.Indent() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, err := scene.NewRoot(scene.RootConfig{Element: tc.element})
			testcheck.NoError(t, err)
			t.Cleanup(root.Close)
			before, revision := tc.state(), root.Progress().ModelRevision
			tc.element.ReadOnly(func() { rejectAppearanceChange(t, tc.change) })
			if !reflect.DeepEqual(tc.state(), before) || root.Progress().ModelRevision != revision {
				t.Fatal("read-only rejection changed the appearance or revision")
			}
			frame, err := root.Prepare(grid.NewSurface(12, 4).View())
			testcheck.NoError(t, err)
			rejectAppearanceChange(t, tc.change)
			frame.Abort()
			if !reflect.DeepEqual(tc.state(), before) || root.Progress().ModelRevision != revision {
				t.Fatal("pending-frame rejection changed the appearance or revision")
			}
			changed := root.Changes()
			tc.change()
			if reflect.DeepEqual(tc.state(), before) || root.Progress().ModelRevision <= revision {
				t.Fatal("accepted appearance change was not published")
			}
			select {
			case <-changed:
			default:
				t.Fatal("accepted appearance change did not wake the scene")
			}
		})
	}
}

func rejectAppearanceChange(t *testing.T, change func()) {
	t.Helper()
	defer func() {
		failure, ok := recover().(error)
		if !ok || !errors.Is(failure, scene.ErrBusy) {
			t.Errorf("rejected change = %v, want ErrBusy", failure)
		}
	}()
	change()
}

func TestEditorOwnsItsHints(t *testing.T) {
	hints := []keymap.Action{base.Yank}
	editor := kit.NewEditor(kit.EditorConfig{Hints: hints})
	hints[0] = base.Cancel
	editor.Hints()[0] = base.Cancel
	if got := editor.Hints(); len(got) != 1 || got[0] != base.Yank {
		t.Fatalf("caller mutated owned hints: %v", got)
	}
}
