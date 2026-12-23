package base_test

import (
	"cmp"
	"errors"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestCollectionFocusProjectionReadsOnlyThePublishedRowsAndSelection(t *testing.T) {
	for _, kind := range []string{"items", "select", "multi", "sort", "pattern", "branch", "completion"} {
		t.Run(kind, func(t *testing.T) {
			var part scene.Element
			var change func()
			var complete func() bool
			switch kind {
			case "items":
				l := base.NewList(base.ListConfig[int]{})
				l.SetItems([]int{1, 2})
				l.Select(1)
				part, change = l.Element(), func() { l.SetItems([]int{3}) }
				complete = func() bool { n, ok := l.Current(); return ok && n == 3 && l.Selected() == 0 }
			case "select":
				s := base.NewSelect(base.SelectConfig[string]{Items: base.Options("a", "b"), Initial: "b"})
				part, change = s.Element(), func() { s.SetItems(base.Options("c", "a")) }
				complete = func() bool {
					n, ok := s.Chosen()
					return ok && n.Value == "a" && s.Selected() == 1 && s.Revision() == 1
				}
			case "multi":
				m := base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("a", "b"), Initial: []string{"b"}})
				part, change = m.Element(), func() { m.SetItems(base.Options("b", "a")) }
				complete = func() bool { return slices.Equal(m.Taken(), []string{"b"}) && m.Items()[0].Value == "b" }
			case "sort":
				l := numbers(cmp.Compare[int], 3, 1, 2)
				part, change = l.Element(), func() { l.SortBy(0) }
				complete = func() bool {
					n, ok := l.Current()
					return ok && n == 3 && l.Selected() == 2 && slices.Equal(shownItems(l), []int{1, 2, 3})
				}
			case "pattern":
				l := base.NewList(base.ListConfig[string]{Items: []string{"a", "b"}, Text: itself})
				l.Select(1)
				part, change = l.Element(), func() { l.SetPattern("a") }
				complete = func() bool { n, ok := l.Current(); return ok && n == "a" && l.Selected() == 0 && l.Pattern() == "a" }
			case "branch":
				tree := base.NewTree(outline("a", " b", "c"))
				tree.Select(1)
				part, change = tree.Element(), func() { tree.Open(0) }
				complete = func() bool { n, ok := tree.Current(); return ok && n == "c" && shape(tree) == "a/ b/c" }
			case "completion":
				c := base.NewCompletion(base.CompletionConfig{})
				c.Offer(base.Token{Query: "old"}, []base.Candidate{{Text: "old"}})
				part, change = c.Element(), func() { c.Offer(base.Token{Query: "new"}, []base.Candidate{{Text: "new"}}) }
				complete = func() bool {
					n, ok := c.Current()
					token, _ := c.Token()
					return ok && token.Query == "new" && n.Text == "new"
				}
			}
			checking, observed := false, false
			part.SetFocusable(func() bool {
				observed = observed || checking
				if checking && !complete() {
					t.Error("focus predicate saw an incomplete collection publication")
				}
				return true
			})
			root, err := scene.NewRoot(scene.RootConfig{Element: part})
			testcheck.NoError(t, err)
			defer root.Close()
			checking = true
			change()
			checking = false
			if !observed || !complete() {
				t.Fatalf("incomplete final state or missing publication (observed=%t)", observed)
			}
		})
	}
}

func TestCollectionSourceCommandsRejectProjectionBeforeChangingInputs(t *testing.T) {
	for _, kind := range []string{"sort", "pattern", "branch"} {
		t.Run(kind, func(t *testing.T) {
			var part scene.Element
			var change func()
			var unchanged func() bool
			switch kind {
			case "sort":
				l := numbers(cmp.Compare[int], 3, 1, 2)
				l.SortBy(0)
				part, change, unchanged = l.Element(), func() { l.ClearSort() }, func() bool { _, sorted := l.Sorted(); return sorted }
			case "pattern":
				l := base.NewList(base.ListConfig[string]{Items: []string{"a", "b"}, Text: itself})
				part, change, unchanged = l.Element(), func() { l.SetPattern("a") }, func() bool { return l.Pattern() == "" }
			case "branch":
				tree := base.NewTree(outline("a", " b"))
				part, change, unchanged = tree.Element(), func() { tree.Open(0) }, func() bool { return tree.Shown() == 1 }
			}
			checking := false
			part.SetFocusable(func() bool {
				if checking {
					change()
				}
				return true
			})
			root, err := scene.NewRoot(scene.RootConfig{Element: part})
			testcheck.NoError(t, err)
			defer root.Close()
			checking = true
			func() {
				defer func() {
					got, _ := recover().(error)
					if !errors.Is(got, scene.ErrBusy) {
						t.Errorf("projection rejection = %v", got)
					}
				}()
				root.Changed()
			}()
			checking = false
			if !unchanged() {
				t.Error("rejected source command changed the model")
			}
		})
	}
}
