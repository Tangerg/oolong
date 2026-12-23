package base_test

import (
	"context"
	"errors"
	"image"
	"runtime"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// deed is one action a list ran on an item.
type deed struct {
	item   string
	action keymap.Action
}

func (d deed) String() string { return string(d.action) + " " + d.item }

// recording returns a list that takes activation and adjustments, declines everything
// else, and what it has done.
func recording(items ...string) (*base.List[string], *[]deed) {
	var done []deed
	list := base.NewList(base.ListConfig[string]{
		Items: items, Text: itself, Keys: base.DefaultSettingsKeys(),
		Actions: []base.RowAction{{ID: scene.ActionIncrement, Label: "Increase", Action: base.Increase}},
		Act: func(_ context.Context, item string, action keymap.Action) (scene.ActionState, error) {
			switch action {
			case base.Activate, base.Increase, base.Decrease:
				done = append(done, deed{item, action})
				return scene.Applied, nil
			default:
				return scene.Unchanged, scene.ErrUnavailable
			}
		},
	})
	return list, &done
}

func TestAnItemIsActedOnByItsKeyAndByAClickOnOneRow(t *testing.T) {
	scenes := scenetest.For(t)
	list, done := recording("one", "two", "three")
	root := scenes.Mount(list)
	draw := func() { root.Draw(grid.NewSurface(10, 3).View()) }
	draw()
	scenes.Focus(list, true)
	point := func(action input.MouseAction, row int) {
		root.Handle(input.Mouse{Pos: image.Pt(1, row), Action: action, Button: input.ButtonLeft})
	}

	root.Handle(input.Key{Code: input.Down})
	draw()
	root.Handle(input.Key{Code: input.Enter})
	root.Handle(input.Key{Code: input.Right})
	point(input.MouseDown, 2)
	point(input.MouseUp, 2)
	point(input.MouseDown, 0)
	point(input.MouseDrag, 1)
	point(input.MouseUp, 1)
	want := []deed{{"two", base.Activate}, {"two", base.Increase}, {"three", base.Activate}}
	if !slices.Equal(*done, want) {
		t.Fatalf("done %v, want %v: a drag to another row must not act", *done, want)
	}
	if list.Selected() != 1 {
		t.Fatalf("drag left the cursor on %d, want 1", list.Selected())
	}
}

func TestAnActionNobodyTakesIsLeftToTheContainer(t *testing.T) {
	scenes := scenetest.For(t)
	idle := base.NewList(base.ListConfig[string]{Items: []string{"one"}})
	selective, done := recording("one")
	keys := base.DefaultSettingsKeys()
	keys.Bind("rename", input.Chord{Rune: 'r'})
	selective.Bindings().SetMap(keys)
	for _, test := range []struct {
		list *base.List[string]
		key  input.Key
	}{{idle, input.Key{Code: input.Enter}}, {selective, input.Key{Rune: 'r'}}} {
		scenes.Paint(10, 1, test.list)
		if test.list.Bindings().Handle(test.key) {
			t.Fatalf("a list consumed %v although nothing answers it", test.key)
		}
	}
	if len(*done) != 0 || selective.Error() != nil {
		t.Fatalf("a declined action did %v and reported %v", *done, selective.Error())
	}
}

// A key acts on what its reader could see. Pressed after the item under the cursor has
// changed or scrolled away, it is used up rather than handed to whatever contains the
// list, which it was never meant for.
func TestAKeyActsOnlyOnAnItemTheReaderCouldSee(t *testing.T) {
	for _, test := range []struct {
		name string
		hide func(*base.List[string])
	}{
		{"moved", func(list *base.List[string]) { list.Select(2) }},
		{"scrolled away", func(list *base.List[string]) { list.Scroll().By(2) }},
		{"replaced", func(list *base.List[string]) { list.SetItems([]string{"new"}) }},
		{"emptied", func(list *base.List[string]) { list.SetItems(nil) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			scenes := scenetest.For(t)
			list, done := recording("one", "two", "three")
			root := scenes.Mount(list)
			root.Draw(grid.NewSurface(10, 1).View())
			test.hide(list)
			if test.name == "scrolled away" {
				root.Draw(grid.NewSurface(10, 1).View())
			}
			for _, key := range []input.Key{{Code: input.Enter}, {Code: input.Right}} {
				if !list.Bindings().Handle(key) || len(*done) != 0 {
					t.Fatalf("%v did %v although no frame showed the item", key, *done)
				}
			}
		})
	}
}

func TestActionsReachAutomationByRowAddress(t *testing.T) {
	list, done := recording("one", "two", "three")
	root := semanticOwner(t, list.Element())
	address := base.CollectionIndex{ContentRevision: semanticRevision(t, root, list.Element()), Index: 1}
	for _, id := range []scene.ActionID{scene.ActionActivate, scene.ActionIncrement} {
		result, err := root.Invoke(t.Context(), list.Element().Target(), id, address)
		if err != nil || result.State != scene.Applied || list.Selected() != 1 {
			t.Fatalf("%s = %+v, %v; cursor %d", id, result, err, list.Selected())
		}
	}
	if want := []deed{{"two", base.Activate}, {"two", base.Increase}}; !slices.Equal(*done, want) {
		t.Fatalf("done %v, want %v", *done, want)
	}
	idle := base.NewList(base.ListConfig[string]{Items: []string{"one"}})
	root = semanticOwner(t, idle.Element())
	address = base.CollectionIndex{ContentRevision: semanticRevision(t, root, idle.Element())}
	if _, err := root.Invoke(t.Context(), idle.Element().Target(), scene.ActionActivate, address); !errors.Is(err, scene.ErrActionNotFound) {
		t.Fatalf("a list with nothing to do offered an activation: %v", err)
	}
}

// Moving the cursor tells subscribers, who may replace the rows the address was for.
func TestAnActionDoesNotReachARowReplacedByItsOwnCursorMove(t *testing.T) {
	list, done := recording("one", "two")
	root := semanticOwner(t, list.Element())
	address := base.CollectionIndex{ContentRevision: semanticRevision(t, root, list.Element()), Index: 1}
	stop := list.Subscribe(func() {})
	stop()
	replaced := false
	list.Subscribe(func() {
		if !replaced {
			replaced = true
			list.SetItems([]string{"new", "newer"})
		}
	})
	result, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionActivate, address)
	if !errors.Is(err, scene.ErrStale) || result.State != scene.Applied || len(*done) != 0 {
		t.Fatalf("activate = %+v, %v; done %v", result, err, *done)
	}
}

func TestMovementAndActionsCanShareAKeyPrefix(t *testing.T) {
	var keys keymap.Map
	g := input.Chord{Rune: 'g'}
	keys.Bind(base.SelectNext, g)
	keys.Bind(base.Increase, g, g)
	scenes := scenetest.For(t)
	list, done := recording("volume", "speed")
	list.Bindings().SetMap(&keys)
	root := scenes.Mount(list)
	root.Draw(grid.NewSurface(10, 2).View())
	if !root.Handle(input.Key{Rune: 'g'}) || list.Selected() != 0 || len(*done) != 0 {
		t.Fatal("first chord committed the shorter movement")
	}
	if !root.Handle(input.Key{Rune: 'g'}) || list.Selected() != 0 || !slices.Equal(*done, []deed{{"volume", base.Increase}}) {
		t.Fatalf("second chord selected %d and did %v, want row zero increased", list.Selected(), *done)
	}
}

// outcome is a list whose every action ends the way the test says.
func outcome(end func(item string, action keymap.Action) (scene.ActionState, error)) *base.List[string] {
	return base.NewList(base.ListConfig[string]{
		Items: []string{"volume"}, Text: itself, Keys: base.DefaultSettingsKeys(),
		Actions: []base.RowAction{{ID: scene.ActionIncrement, Label: "Increase", Action: base.Increase}},
		Act: func(_ context.Context, item string, action keymap.Action) (scene.ActionState, error) {
			return end(item, action)
		},
	})
}

func TestRequestsReportAcceptedEffectsAlongsideErrorsToTheirCaller(t *testing.T) {
	physical, problem := errors.New("physical request failed"), errors.New("request has a later failure")
	for _, state := range []scene.ActionState{scene.Unchanged, scene.Applied, scene.Started} {
		end := func() (scene.ActionState, error) { return scene.Unchanged, physical }
		list := outcome(func(string, keymap.Action) (scene.ActionState, error) { return end() })
		root := scenetest.For(t).Mount(list)
		root.Draw(grid.NewSurface(20, 2).View())
		if !root.Handle(input.Key{Code: input.Right}) || !errors.Is(list.Error(), physical) {
			t.Fatal("physical failure did not retain its consumed input and feedback")
		}
		end = func() (scene.ActionState, error) { return state, problem }
		before, changed := root.Progress().ModelRevision, root.Changes()
		got, err := list.Request(t.Context(), 0, base.Increase)
		if got != state || !errors.Is(err, problem) || !errors.Is(list.Error(), physical) {
			t.Fatalf("program request = %v, %v, feedback=%v", got, err, list.Error())
		}
		assertModelPublication(t, root.Root, before, changed, state != scene.Unchanged)
		address := base.CollectionIndex{ContentRevision: semanticRevision(t, root.Root, list.Element())}
		invoked, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionIncrement, address)
		if invoked.State != state || !errors.Is(err, problem) || !errors.Is(list.Error(), physical) {
			t.Fatalf("semantic request = %+v, %v, feedback=%v", invoked, err, list.Error())
		}
		node := observedNode(t, root.Root, list.Element())
		if !node.State.Has(scene.StateInvalid) || node.Description != physical.Error() {
			t.Fatalf("physical semantic feedback = %+v", node.Semantic)
		}
	}
}

func TestRequestRefusesWhatItCannotAddressBeforeCallingTheApplication(t *testing.T) {
	list, done := recording("volume")
	ctx, cancel := context.WithCancelCause(t.Context())
	cause := errors.New("caller stopped")
	cancel(cause)
	if state, err := list.Request(ctx, 0, base.Increase); state != scene.Unchanged || !errors.Is(err, cause) {
		t.Fatalf("cancelled request = %v, %v", state, err)
	}
	for _, row := range []int{-1, 1} {
		if state, err := list.Request(t.Context(), row, base.Increase); state != scene.Unchanged || !errors.Is(err, scene.ErrUnavailable) {
			t.Fatalf("request for row %d = %v, %v", row, state, err)
		}
	}
	idle := base.NewList(base.ListConfig[string]{Items: []string{"volume"}})
	if state, err := idle.Request(t.Context(), 0, base.Increase); state != scene.Unchanged || !errors.Is(err, scene.ErrUnavailable) {
		t.Fatalf("read-only request = %v, %v", state, err)
	}
	if len(*done) != 0 || list.Error() != nil {
		t.Fatalf("boundary refusal reached the application or its reader: done=%v, error=%v", *done, list.Error())
	}
}

func TestFeedbackBelongsToTheNewestReentrantAction(t *testing.T) {
	older, newer := errors.New("older request failed"), errors.New("newer request failed")
	key := input.Key{Code: input.Right}
	for _, exit := range []string{"return", "panic", "Goexit"} {
		for _, latest := range []error{nil, newer} {
			var root *scenetest.Scene
			calls := 0
			list := outcome(func(string, keymap.Action) (scene.ActionState, error) {
				calls++
				if calls > 1 {
					return scene.Unchanged, latest
				}
				if !root.Handle(key) {
					t.Fatal("reentrant right arrow was declined")
				}
				if exit == "Goexit" {
					runtime.Goexit()
				}
				if exit == "panic" {
					panic("interrupted callback")
				}
				return scene.Unchanged, older
			})
			root = scenetest.For(t).Mount(list)
			root.Draw(grid.NewSurface(20, 2).View())
			if exit == "return" {
				root.Handle(key)
			} else {
				runInterruptedCallback(t, exit, func() { root.Handle(key) })
			}
			if calls != 2 || !errors.Is(list.Error(), latest) {
				t.Fatalf("%s: %d requests, feedback %v, want two requests and %v", exit, calls, list.Error(), latest)
			}
		}
	}
}

// Declining is not an outcome: it must not silence the action it was tried inside.
func TestADeclinedActionLeavesTheOneAroundItItsFeedback(t *testing.T) {
	problem := errors.New("setting failed")
	var list *base.List[string]
	list = outcome(func(_ string, action keymap.Action) (scene.ActionState, error) {
		if action != base.Increase {
			return scene.Unchanged, scene.ErrUnavailable
		}
		if list.Do("other") {
			t.Fatal("an unknown action was taken")
		}
		return scene.Unchanged, problem
	})
	if !list.Do(base.Increase) || !errors.Is(list.Error(), problem) {
		t.Fatalf("feedback = %v, want %v", list.Error(), problem)
	}
	if list.Do("other") || !errors.Is(list.Error(), problem) {
		t.Fatalf("a declined action replaced the feedback with %v", list.Error())
	}
}

func TestAnErrorIsShownBelowTheRowsUntilTheNextAction(t *testing.T) {
	scenes := scenetest.For(t)
	problem := errors.New("setting failed")
	list := outcome(func(string, keymap.Action) (scene.ActionState, error) { return scene.Unchanged, problem })
	root := scenes.Mount(list)
	root.Draw(grid.NewSurface(20, 2).View())
	for _, want := range []int{2, 1} {
		before, changed := root.Progress().ModelRevision, root.Changes()
		if !root.Handle(input.Key{Code: input.Right}) || !errors.Is(list.Error(), problem) {
			t.Fatalf("physical feedback = %v, want %v", list.Error(), problem)
		}
		assertModelPublication(t, root.Root, before, changed, true)
		if got := list.HeightForWidth(20); got != want {
			t.Fatalf("a list with error %v asks for %d rows, want %d", list.Error(), got, want)
		}
		root.Draw(grid.NewSurface(20, 2).View())
		problem = nil
	}
	if _, hit := list.Hit(image.Pt(0, 1)); hit {
		t.Fatal("the row an error had is still an item")
	}
}

func TestRequestCannotChangeAListBeingReadOrPresented(t *testing.T) {
	list := outcome(func(string, keymap.Action) (scene.ActionState, error) {
		t.Error("a refused request reached the application")
		return scene.Unchanged, nil
	})
	root := semanticOwner(t, list.Element())
	request := func() { _, _ = list.Request(t.Context(), 0, base.Increase) }
	failure, _ := configurationFailure(func() { list.Element().ReadOnly(request) }).(error)
	if !errors.Is(failure, scene.ErrBusy) {
		t.Fatalf("read-only request = %v", failure)
	}
	frame, err := root.Prepare(grid.NewSurface(12, 1).View())
	testcheck.NoError(t, err)
	failure, _ = configurationFailure(request).(error)
	frame.Abort()
	if !errors.Is(failure, scene.ErrBusy) {
		t.Fatalf("pending frame request = %v", failure)
	}
}

func TestARowsActionSeesItsItemUnderTheCursor(t *testing.T) {
	scenes := scenetest.For(t)
	var list *base.List[string]
	var current []string
	list = base.NewList(base.ListConfig[string]{
		Items: []string{"one", "two"},
		Act: func(context.Context, string, keymap.Action) (scene.ActionState, error) {
			item, _ := list.Current()
			current = append(current, item)
			return scene.Applied, nil
		},
	})
	group := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{{Element: list.Element(), Size: layout.Flex(1)}}})
	root := scenes.Mount(group.Element())
	root.Draw(grid.NewSurface(10, 2).View())
	root.Handle(regionPress(0, 1))
	root.Handle(regionRelease(0, 1))
	address := base.CollectionIndex{ContentRevision: observedNode(t, root.Root, list.Element()).Content.Revision}
	_, err := root.Invoke(t.Context(), list.Element().Target(), scene.ActionActivate, address)
	testcheck.NoError(t, err)
	if !slices.Equal(current, []string{"two", "one"}) {
		t.Fatalf("actions found %q under the cursor, want the item each was for", current)
	}
}
