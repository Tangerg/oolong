package base_test

import (
	"context"
	"errors"
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func dialogFixture(t *testing.T, scenes *scenetest.Scope, dismissOutside bool) (*base.Dialog, *base.Button, *base.Editor, *scenetest.Scene) {
	t.Helper()
	body := base.NewEditor(base.EditorConfig{Initial: "body"})
	dialog := base.NewDialog(base.DialogConfig{Title: "Dialog", Description: "description", Content: body.Element(), Place: func(image.Point) image.Rectangle { return image.Rect(2, 1, 10, 4) }, DismissOutside: dismissOutside})
	trigger := dialog.Trigger("Open")
	group := scene.NewGroup(scene.GroupConfig{Overlay: true, Items: []scene.Item{{Element: trigger.Element(), Size: layout.Flex(1)}, {Element: dialog.Element(), Size: layout.Flex(1)}}})
	root := scenes.Mount(group.Element())
	root.Draw(grid.NewSurface(12, 5).View())
	return dialog, trigger, body, root
}

func TestDialogOwnsOpenPolicyAndSceneRestoresFocus(t *testing.T) {
	scenes := scenetest.For(t)

	dialog, trigger, body, root := dialogFixture(t, scenes, true)
	if dialog.Open() || !trigger.Element().Focused() {
		t.Fatal("closed dialog stole focus")
	}
	result, err := trigger.Press(t.Context())
	if err != nil || result.State != scene.Applied {
		t.Fatal(result, err)
	}
	root.Draw(grid.NewSurface(12, 5).View())
	if !dialog.Open() || !body.Element().Focused() {
		t.Fatal("opened dialog has no focused body")
	}
	root.Handle(input.Key{Code: input.Esc})
	root.FlushNotifications()
	if dialog.Open() || !trigger.Element().Focused() || body.Element().Alive() {
		t.Fatal("dismiss did not revoke body and restore trigger")
	}
}

func TestOnlyAPressBesideADialogDismissesIt(t *testing.T) {
	dialog := base.NewDialog(base.DialogConfig{
		Initial: true, Content: scene.NewElement(scene.ElementConfig{}), DismissOutside: true,
		Place: func(image.Point) image.Rectangle { return image.Rect(2, 1, 10, 4) },
	})
	root := scenetest.For(t).Mount(dialog)
	root.Draw(grid.NewSurface(12, 5).View())
	if root.Handle(regionPress(3, 2)); !dialog.Open() {
		t.Fatal("a press that the content did not take dismissed the dialog")
	}
	if root.Handle(regionPress(0, 0)); dialog.Open() {
		t.Fatal("a press beside the dialog left it open")
	}
}

func TestADialogTakesNoKeyTypedBeforeItAppears(t *testing.T) {
	scenes := scenetest.For(t)

	dialog, trigger, body, root := dialogFixture(t, scenes, false)
	if _, err := trigger.Press(t.Context()); err != nil {
		t.Fatal(err)
	}
	root.Handle(input.Key{Rune: 'x'})
	root.Handle(input.Paste{Text: "unseen"})
	root.Handle(input.Key{Code: input.Esc})
	if !dialog.Open() || body.Text() != "body" {
		t.Fatalf("unseen dialog answered: open=%t text=%q", dialog.Open(), body.Text())
	}
	root.Draw(grid.NewSurface(12, 5).View())
	root.Handle(input.Key{Code: input.Esc})
	if dialog.Open() {
		t.Fatal("presented dialog refused its close key")
	}
}

func TestDialogCanCloseUnderANewerModalWithoutDismissingIt(t *testing.T) {
	scenes := scenetest.For(t)

	firstBody := base.NewEditor(base.EditorConfig{})
	secondBody := base.NewEditor(base.EditorConfig{})
	first := base.NewDialog(base.DialogConfig{Content: firstBody.Element()})
	second := base.NewDialog(base.DialogConfig{Content: secondBody.Element()})
	group := scene.NewGroup(scene.GroupConfig{Overlay: true, Items: []scene.Item{{Element: first.Element()}, {Element: second.Element()}}})
	root := scenes.Mount(group.Element())
	first.Show()
	second.Show()
	root.Draw(grid.NewSurface(10, 3).View())
	first.Dismiss()
	root.FlushNotifications()
	if first.Open() || !second.Open() || !secondBody.Element().Focused() {
		t.Fatal("older modal dismissed newer scope")
	}
}

func TestDialogTriggerOnlyActivatesOnMatchingRelease(t *testing.T) {
	scenes := scenetest.For(t)

	dialog, trigger, _, root := dialogFixture(t, scenes, true)
	root.Handle(regionPress(1, 0))
	if dialog.Open() {
		t.Fatal("button activated before release")
	}
	root.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonRight, Pos: image.Pt(1, 0)})
	if dialog.Open() {
		t.Fatal("foreign button release activated trigger")
	}
	root.Handle(regionRelease(1, 0))
	if !dialog.Open() {
		t.Fatal("matching release did not activate trigger")
	}
	dialog.Dismiss()
	root.Draw(grid.NewSurface(12, 5).View())
	root.Handle(regionPress(1, 0))
	root.Handle(regionRelease(30, 0))
	if dialog.Open() {
		t.Fatal("outside release clicked trigger")
	}
	result, err := trigger.Press(context.Background())
	if err != nil || result.State != scene.Applied {
		t.Fatal("typed action diverged from button", err)
	}
}

func TestDialogRejectsSemanticMutationDuringPaint(t *testing.T) {
	scenes := scenetest.For(t)

	body := scene.NewElement(scene.ElementConfig{})
	var dialog *base.Dialog
	dialog = base.NewDialog(base.DialogConfig{Initial: true, Content: body, Backdrop: func(scene.Frame) { dialog.Dismiss() }})
	root := scenes.Mount(dialog)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("paint changed open owner")
			}
		}()
		root.Draw(grid.NewSurface(10, 3).View())
	}()
	if !dialog.Open() {
		t.Fatal("rejected phase changed open state before failure")
	}
}

func TestDialogTraversesFocusOncePerFreshPress(t *testing.T) {
	scenes := scenetest.For(t)

	for _, tc := range []struct {
		name  string
		mods  input.Mods
		steps []int
	}{
		{"tab", 0, []int{1, 2, 0}},
		{"shift_tab", input.Shift, []int{2, 1, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := []*base.Field{questionField(), questionField(), questionField()}
			form := base.NewForm(base.FormConfig{Fields: fields})
			dialog := base.NewDialog(base.DialogConfig{Initial: true, Content: form.Element(), Place: func(image.Point) image.Rectangle { return image.Rect(0, 0, 20, 8) }})
			root := scenes.Mount(dialog)
			root.Draw(grid.NewSurface(20, 8).View())
			focused := func() int {
				for i, field := range fields {
					if field.Control().Element().Focused() {
						return i
					}
				}
				return -1
			}
			if focused() != 0 {
				t.Fatalf("initial focus = %d", focused())
			}
			press := func(transition input.Transition) {
				root.Handle(input.Key{Code: input.Tab, Mods: tc.mods, Transition: transition})
				root.FlushNotifications()
			}
			for step, want := range tc.steps {
				for _, transition := range []input.Transition{input.Press, input.Repeat, input.Repeat} {
					press(transition)
					if got := focused(); got != want {
						t.Fatalf("step %d transition %d moved focus to %d, want %d", step, transition, got, want)
					}
				}
			}
			press(input.Release)
			if got, want := focused(), tc.steps[2]; got != want {
				t.Fatalf("release moved focus to %d, want it to stay on %d", got, want)
			}
		})
	}
}

func TestDialogHonorsExplicitTabBinding(t *testing.T) {
	scenes := scenetest.For(t)
	keys := base.DefaultDialogKeys()
	keys.Bind(base.Close, input.Chord{Code: input.Tab})
	body := base.NewButton(base.ButtonConfig{Label: "inside"})
	dialog := base.NewDialog(base.DialogConfig{Initial: true, Content: body.Element(), Keys: keys})
	root := scenes.Mount(dialog)
	root.Draw(grid.NewSurface(20, 3).View())
	if !root.Handle(input.Key{Code: input.Tab}) || dialog.Open() {
		t.Fatal("Tab did not run its explicit Close action")
	}
}

func TestDeferredDialogTraversalUsesKeyboardLease(t *testing.T) {
	scenes := scenetest.For(t)
	keys, resolve := deferredKeys(base.FocusNext, base.FocusPrev)
	first := scene.NewElement(scene.ElementConfig{Focusable: func() bool { return true }})
	second := scene.NewElement(scene.ElementConfig{Focusable: func() bool { return true }})
	content := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: first}, {Element: second}}})
	dialog := base.NewDialog(base.DialogConfig{Initial: true, Content: content.Element(), Keys: keys})
	root := scenes.Mount(dialog)
	root.Draw(grid.NewSurface(20, 3).View())
	focusElement(t, first)
	if !root.Handle(input.Key{Rune: 'x'}) || *resolve == nil {
		t.Fatal("dialog traversal was not deferred")
	}
	(*resolve)()
	if !second.Focused() {
		t.Fatal("deferred traversal did not move focus after the event expired")
	}
}

func TestDialogReopenWaitsForDetachedContentCleanup(t *testing.T) {
	scenes := scenetest.For(t)

	dialog, _, body, root := dialogFixture(t, scenes, true)
	dialog.Show()
	root.Draw(grid.NewSurface(12, 5).View())
	dialog.Dismiss()
	func() {
		defer func() {
			if err, _ := recover().(error); !errors.Is(err, scene.ErrCleanupPending) {
				t.Fatalf("same-turn reopen recovered %v, want ErrCleanupPending", err)
			}
		}()
		dialog.Show()
	}()
	if dialog.Open() {
		t.Fatal("rejected reopen changed open state")
	}
	root.FlushNotifications()
	dialog.Show()
	root.FlushNotifications()
	if !dialog.Open() || !body.Element().Focused() {
		t.Fatal("reopen after cleanup did not restore content")
	}
}

func TestReusedDialogCannotAnswerAnEarlierPresentation(t *testing.T) {
	dialog, _, body, root := dialogFixture(t, scenetest.For(t), true)
	dialog.Show()
	root.Draw(grid.NewSurface(12, 5).View())
	old := dialog.Presentation()
	dialog.Show()
	current := dialog.Presentation()
	root.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft})
	root.Handle(input.Key{Rune: 'x'})
	if old.Valid() || !current.Valid() || body.Text() != "body" {
		t.Fatal("a previous click, key or callback reached the new presentation")
	}
	root.Draw(grid.NewSurface(12, 5).View())
	root.Handle(input.Key{Code: input.Esc})
	if current.Valid() || dialog.Open() {
		t.Fatal("the visible presentation did not close")
	}
}

func TestLayeredDialogDelegatesCloseAndResumesAtThePreviousField(t *testing.T) {
	layers := base.NewLayers(base.LayersConfig{})
	root := scenetest.For(t).Mount(layers.Element())
	first, second := base.NewEditor(base.EditorConfig{}), base.NewEditor(base.EditorConfig{})
	body := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: first.Element()}, {Element: second.Element()}}})
	calls := 0
	dialog := base.NewDialog(base.DialogConfig{Content: body.Element(), Layers: layers, CloseRequest: func() { calls++ }})
	dialog.Show()
	root.Draw(grid.NewSurface(30, 6).View())
	if err := second.Element().RequestFocus(); err != nil {
		t.Fatal(err)
	}
	if !root.Handle(input.Key{Code: input.Esc}) || calls != 1 || !dialog.Foreground() {
		t.Fatalf("close requests=%d open=%v", calls, dialog.Open())
	}
	if !dialog.Pause() || len(layers.Overlays()) != 0 {
		t.Fatal("parked dialog remained mounted")
	}
	root.FlushNotifications()
	dialog.Show()
	if !second.Element().Focused() {
		t.Fatal("focused field lost on resume")
	}
	dialog.Dismiss()
	if calls != 1 || dialog.Foreground() {
		t.Fatal("direct dismissal requested permission again")
	}
}
