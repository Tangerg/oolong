package base_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

const (
	saveWork keymap.Action = "save"
	leaveApp keymap.Action = "leave"
)

// prefixed binds action to a sequence whose second key an editor would type.
func prefixed(action keymap.Action) *keymap.Map {
	keys := &keymap.Map{}
	keys.Bind(action, input.Ctrl.Rune('x'), input.Chord{Rune: 's'})
	return keys
}

func bound(action keymap.Action, chord input.Chord) *keymap.Map {
	keys := &keymap.Map{}
	keys.Bind(action, chord)
	return keys
}

// presented mounts element on the screen, so that a modal layer in it accepts keys.
func presented(t *testing.T, element scene.Element) *scenetest.Scene {
	t.Helper()
	root := scenetest.For(t).Mount(element)
	root.Draw(grid.NewSurface(20, 6).View())
	return root
}

func TestASequenceKeepsItsLaterKeysFromTheControlsInside(t *testing.T) {
	for name, surround := range map[string]func(*base.Editor) (scene.Element, func() bool){
		"shortcuts": func(editor *base.Editor) (scene.Element, func() bool) {
			ran := false
			shortcuts := base.NewShortcuts(base.ShortcutsConfig{Content: editor.Element(), Keys: prefixed(saveWork), Do: func(action keymap.Action) bool {
				ran = action == saveWork
				return true
			}})
			return shortcuts.Element(), func() bool { return ran }
		},
		"form": func(editor *base.Editor) (scene.Element, func() bool) {
			ran := false
			form := base.NewForm(base.FormConfig{Fields: []*base.Field{fieldOf(editor)}, Keys: prefixed(base.Submit), Submit: func(base.SubmissionID) (scene.ActionState, error) {
				ran = true
				return scene.Applied, nil
			}})
			return form.Element(), func() bool { return ran }
		},
		"dialog": func(editor *base.Editor) (scene.Element, func() bool) {
			dialog := base.NewDialog(base.DialogConfig{Initial: true, Content: editor.Element(), Keys: prefixed(base.Close)})
			return dialog.Element(), func() bool { return !dialog.Open() }
		},
		"tabs": func(editor *base.Editor) (scene.Element, func() bool) {
			tabs := base.NewTabs(base.TabsConfig{Keys: prefixed(base.NextTab), Items: []base.Tab{
				{Title: "one", Content: editor.Element()}, {Title: "two", Content: scene.NewElement(scene.ElementConfig{})},
			}})
			return tabs.Element(), func() bool { return tabs.Selected() == 1 }
		},
		"viewport": func(editor *base.Editor) (scene.Element, func() bool) {
			viewport := base.NewViewport(base.ViewportConfig{Content: editor.Element(), Keys: prefixed(base.ScrollBottom)})
			return viewport.Element(), func() bool { return viewport.Scroll().Offset() != 0 }
		},
	} {
		t.Run(name, func(t *testing.T) {
			editor := base.NewEditor(base.EditorConfig{Initial: strings.Repeat("row\n", 20)})
			before := editor.Text()
			element, ran := surround(editor)
			root := presented(t, element)
			focusElement(t, editor.Element())
			root.Handle(input.Key{Rune: 's'})
			if editor.Text() == before || ran() {
				t.Fatal("the editor did not get a key that no sequence was waiting for")
			}
			before = editor.Text()
			root.Handle(input.Key{Rune: 'x', Mods: input.Ctrl})
			root.Handle(input.Key{Rune: 's'})
			if editor.Text() != before {
				t.Fatal("the editor typed the second key of a sequence")
			}
			if !ran() {
				t.Fatal("the finished sequence did not run its action")
			}
		})
	}
}

func TestAKeyThatEndsASequenceStillReachesTheContent(t *testing.T) {
	keys := prefixed(saveWork)
	keys.Bind(leaveApp, input.Ctrl.Rune('x'))
	var ran []keymap.Action
	editor := base.NewEditor(base.EditorConfig{})
	shortcuts := base.NewShortcuts(base.ShortcutsConfig{Content: editor.Element(), Keys: keys, Do: func(action keymap.Action) bool {
		ran = append(ran, action)
		return true
	}})
	root := presented(t, shortcuts.Element())
	root.Handle(input.Key{Rune: 'x', Mods: input.Ctrl})
	root.Handle(input.Key{Rune: 'q'})
	if !slices.Equal(ran, []keymap.Action{leaveApp}) || editor.Text() != "q" {
		t.Fatalf("the interrupted sequence ran %q and the editor holds %q", ran, editor.Text())
	}
}

func TestShortcutsComeBehindTheirContentUnlessTheyAreFirst(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first bool
		// ran is how often the shortcuts got a key the editor uses and one it does not.
		ran  []keymap.Action
		text string
	}{
		{name: "behind", ran: []keymap.Action{leaveApp}, text: "s"},
		{name: "first", first: true, ran: []keymap.Action{saveWork, leaveApp}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keys := bound(saveWork, input.Chord{Rune: 's'})
			keys.Bind(leaveApp, input.Ctrl.Rune('q'))
			var ran []keymap.Action
			editor := base.NewEditor(base.EditorConfig{})
			shortcuts := base.NewShortcuts(base.ShortcutsConfig{Content: editor.Element(), Keys: keys, First: tc.first, Do: func(action keymap.Action) bool {
				ran = append(ran, action)
				return true
			}})
			root := presented(t, shortcuts.Element())
			root.Handle(input.Key{Rune: 's'})
			root.Handle(input.Key{Rune: 'q', Mods: input.Ctrl})
			if !slices.Equal(ran, tc.ran) || editor.Text() != tc.text {
				t.Fatalf("shortcuts ran %q and the editor holds %q, want %q and %q", ran, editor.Text(), tc.ran, tc.text)
			}
		})
	}
}

func TestADeclinedShortcutLeavesItsKeyToTheRest(t *testing.T) {
	for _, first := range []bool{false, true} {
		editor := base.NewEditor(base.EditorConfig{})
		outer := 0
		inner := base.NewShortcuts(base.ShortcutsConfig{Content: editor.Element(), Keys: bound(leaveApp, input.Ctrl.Rune('q')), First: first})
		around := base.NewShortcuts(base.ShortcutsConfig{Content: inner.Element(), Keys: bound(leaveApp, input.Ctrl.Rune('q')), Do: func(keymap.Action) bool {
			outer++
			return true
		}})
		root := presented(t, around.Element())
		if !root.Handle(input.Key{Rune: 'q', Mods: input.Ctrl}) || outer != 1 {
			t.Fatalf("first=%v: the declined key reached the shortcuts around it %d times", first, outer)
		}
	}
}

func TestOnlyFirstShortcutsAnswerBehindAModalLayer(t *testing.T) {
	var ran []keymap.Action
	do := func(action keymap.Action) bool {
		ran = append(ran, action)
		return true
	}
	body := scene.NewElement(scene.ElementConfig{Focusable: func() bool { return true }})
	dialog := base.NewDialog(base.DialogConfig{Initial: true, Content: scene.NewElement(scene.ElementConfig{Focusable: func() bool { return true }})})
	layers := scene.NewGroup(scene.GroupConfig{Overlay: true, Items: []scene.Item{{Element: body}, {Element: dialog.Element()}}})
	behind := base.NewShortcuts(base.ShortcutsConfig{Content: layers.Element(), Keys: bound(saveWork, input.Ctrl.Rune('s')), Do: do})
	first := base.NewShortcuts(base.ShortcutsConfig{Content: behind.Element(), Keys: bound(leaveApp, input.Ctrl.Rune('q')), Do: do, First: true})
	root := presented(t, first.Element())
	press := func() {
		ran = nil
		root.Handle(input.Key{Rune: 's', Mods: input.Ctrl})
		root.Handle(input.Key{Rune: 'q', Mods: input.Ctrl})
	}
	press()
	if !slices.Equal(ran, []keymap.Action{leaveApp}) {
		t.Fatalf("behind an open dialog the shortcuts ran %q", ran)
	}
	dialog.Dismiss()
	press()
	if !slices.Equal(ran, []keymap.Action{saveWork, leaveApp}) {
		t.Fatalf("with the dialog closed the shortcuts ran %q", ran)
	}
}

func TestShortcutsTakeTheirContentsRoom(t *testing.T) {
	content := scene.NewElement(scene.ElementConfig{Measure: func(axis layout.Axis, _ int) int {
		if axis == layout.Down {
			return 3
		}
		return 7
	}, Paint: func(frame scene.Frame) {
		width, height := frame.Size()
		frame.Fill(grid.Area(0, 0, width, height), grid.Style{Attr: grid.Bold})
	}})
	shortcuts := base.NewShortcuts(base.ShortcutsConfig{Content: content}).Element()
	if down, across := shortcuts.Measure(layout.Down, 10), shortcuts.Measure(layout.Across, 10); down != 3 || across != 7 {
		t.Fatalf("shortcuts measured %d rows and %d columns, want their content's 3 and 7", down, across)
	}
}
