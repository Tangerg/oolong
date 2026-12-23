package base_test

import (
	"cmp"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestCollectionPreparationCannotMutateTheSelectionItProjects(t *testing.T) {
	denied := func(attempt func()) bool {
		var failure error
		func() { defer func() { failure, _ = recover().(error) }(); attempt() }()
		return errors.Is(failure, scene.ErrBusy)
	}
	t.Run("sort", func(t *testing.T) {
		var list *base.List[int]
		list = numbers(func(a, b int) int {
			if !denied(func() { list.Select(1) }) {
				t.Fatal("comparator moved the cursor before ordering committed")
			}
			return cmp.Compare(a, b)
		}, 3, 2, 1)
		list.SortBy(0)
		if value, _ := list.Current(); value != 3 {
			t.Fatal(value)
		}
	})
	t.Run("pattern", func(t *testing.T) {
		var list *base.List[string]
		list = base.NewList(base.ListConfig[string]{Items: []string{"alfa", "beta"}, Text: func(s string) string {
			if !denied(func() { list.Select(1) }) {
				t.Fatal("ranking moved the source cursor")
			}
			return s
		}})
		list.SetPattern("a")
	})
	t.Run("depth", func(t *testing.T) {
		var tree *base.Tree[int]
		config := base.TreeConfig[int]{Items: []int{0, 1}, Depth: func(level int) int {
			if tree != nil && !denied(func() { tree.Open(0) }) {
				t.Fatal("reading a depth opened a branch of the hierarchy being replaced")
			}
			return level
		}}
		tree = base.NewTree(config)
		tree.SetItems([]int{0, 1, 2})
	})
}

func TestDialogResolverCannotCloseANewerOpening(t *testing.T) {
	scenes := scenetest.For(t)

	var dialog *base.Dialog
	var keys keymap.Map
	keys.Bind("prefix", input.Chord{Rune: 'g'})
	keys.Bind("long", input.Chord{Rune: 'g'}, input.Chord{Rune: 'g'})
	keys.SetResolver(func(time.Duration, func()) func() { return func() { dialog.Dismiss(); dialog.Show() } })
	closes := 0
	dialog = base.NewDialog(base.DialogConfig{Initial: true, Keys: &keys, Content: scene.NewElement(scene.ElementConfig{}), Dismissed: func() { closes++ }})
	r := scenes.Mount(dialog)
	r.Draw(grid.NewSurface(8, 2).View())
	r.Handle(input.Key{Rune: 'g'})
	dialog.Dismiss()
	if !dialog.Open() || closes != 1 {
		t.Fatalf("old dismissal replaced its successor: open=%t closes=%d", dialog.Open(), closes)
	}
}

type guardedVirtual struct{ measure func() }

func (guardedVirtual) Revision() uint64       { return 1 }
func (guardedVirtual) Len() int               { return 1 }
func (guardedVirtual) Key(int) base.ItemKey   { return "one" }
func (s guardedVirtual) Measure(int, int) int { s.measure(); return 1 }

func TestStandaloneQueriesUseTheSamePurePhaseAsSceneQueries(t *testing.T) {
	var b *base.Button
	b = base.NewButton(base.ButtonConfig{Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
		return scene.ActionResult[struct{}]{}, nil
	}, Availability: func() scene.Availability {
		if err := b.Element().CheckMutation(); !errors.Is(err, scene.ErrBusy) {
			t.Errorf("button availability runs in writable phase: %v", err)
		}
		return scene.Availability{}
	}})
	b.Availability()
	var w *base.VirtualWindow
	w = base.NewVirtualWindow(base.VirtualConfig{Source: guardedVirtual{measure: func() {
		if e := w.Element().CheckMutation(); !errors.Is(e, scene.ErrBusy) {
			t.Errorf("virtual measurement runs in writable phase: %v", e)
		}
	}}, Build: func(base.ItemKey) scene.Element {
		if e := w.Element().CheckMutation(); e != nil {
			t.Errorf("virtual materialization lost owner phase: %v", e)
		}
		return scene.NewElement(scene.ElementConfig{})
	}})
	if _, err := w.Resolve(10, 2, 0); err != nil {
		t.Fatal(err)
	}
}

type measuringCompletion struct {
	base.DefaultCompletionRenderer
	measure func()
}

func (r measuringCompletion) Width(candidate base.Candidate) int {
	r.measure()
	return r.DefaultCompletionRenderer.Width(candidate)
}

func TestCompletionCannotDismissItselfWhileComputingItsWidth(t *testing.T) {
	c := base.NewCompletion(base.CompletionConfig{})
	c.SetRenderer(measuringCompletion{measure: func() { c.Dismiss() }})
	c.Offer(base.Token{}, []base.Candidate{{Text: "abc"}})
	var failure error
	func() { defer func() { failure, _ = recover().(error) }(); c.Width() }()
	if !errors.Is(failure, scene.ErrBusy) || !c.Open() {
		t.Fatalf("measurement changed its own offer: failure=%v open=%v", failure, c.Open())
	}
}
