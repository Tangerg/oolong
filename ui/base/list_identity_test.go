package base_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestReadingAKeyCannotChangeTheSelection(t *testing.T) {
	var list *base.List[string]
	reading := false
	list = base.NewList(base.ListConfig[string]{Items: []string{"one", "two"}, Key: func(item string) string {
		if reading {
			list.Select(1)
		}
		return item
	}})
	reading = true
	err, _ := configurationFailure(func() { list.SetItems([]string{"two", "one"}) }).(error)
	if !errors.Is(err, scene.ErrBusy) || list.Selected() != 0 || !slices.Equal(list.Items(), []string{"one", "two"}) {
		t.Fatalf("reading a key returned %v, selection %d, items %v", err, list.Selected(), list.Items())
	}
}

func TestReplacingItemsKeepsTheCursorOnTheSameItem(t *testing.T) {
	for _, test := range []struct {
		name                     string
		key                      func(string) string
		before, after, selection string
	}{
		{"by key", itself, "b", "new a b c", "b"},
		{"by place without keys", nil, "b", "new a b c", "a"},
		{"on its row when the item is gone", itself, "b", "a c d", "c"},
		{"on the last row when there is no such row", itself, "c", "d e", "e"},
		{"by place where items have no key", func(item string) string {
			if item == "a" || item == "c" {
				return item
			}
			return ""
		}, "b", "c x y a", "x"},
	} {
		t.Run(test.name, func(t *testing.T) {
			items := []string{"a", "b", "c"}
			list := base.NewList(base.ListConfig[string]{Items: items, Key: test.key})
			list.Select(slices.Index(items, test.before))
			list.SetItems(strings.Fields(test.after))
			if got, _ := list.Current(); got != test.selection {
				t.Fatalf("cursor on %q, want %q", got, test.selection)
			}
		})
	}
}

func TestRevisionChangesWithTheRowsAndTheCursor(t *testing.T) {
	list := base.NewList(base.ListConfig[string]{Items: []string{"a", "b"}, Key: itself, Text: itself})
	for _, step := range []struct {
		name    string
		do      func()
		changes bool
	}{
		{"new items around the same cursor", func() { list.SetItems([]string{"a", "b", "c"}) }, true},
		{"a pattern that all items match", func() { list.SetPattern(""); list.SetPattern("a") }, true},
		{"the cursor on another row", func() { list.SetPattern(""); list.Select(1) }, true},
		{"the cursor on the same row", func() { list.Select(1) }, false},
	} {
		before := list.Revision()
		if step.do(); (list.Revision() != before) != step.changes {
			t.Errorf("%s: the revision changed: %t, want %t", step.name, !step.changes, step.changes)
		}
	}
}

func TestItemsThatShareAKeyAreRefusedWhole(t *testing.T) {
	list := base.NewList(base.ListConfig[string]{Items: []string{"a", "b"}, Key: itself, Text: itself})
	list.SetPattern("b")
	published := 0
	list.Subscribe(func() { published++ })
	for name, change := range map[string]func(){
		"items": func() { list.SetItems([]string{"b", "c", "b"}) },
		"reset": func() { list.Reset("", []string{"c", "c"}) },
	} {
		if configurationFailure(change) == nil {
			t.Fatalf("%s accepted two items with one key", name)
		}
	}
	if got := shownItems(list); published != 0 || list.Pattern() != "b" || !slices.Equal(got, []string{"b"}) {
		t.Fatalf("a refused change published %d times and left %q matching %q", published, list.Pattern(), got)
	}
}

func TestARefreshFollowsTheItemButNotANewPattern(t *testing.T) {
	list := base.NewList(base.ListConfig[string]{Items: []string{"alpha", "beta", "gamma"}, Key: itself, Text: itself})
	list.Select(2)
	list.SetItems([]string{"delta", "gamma", "alpha", "beta"})
	if got, _ := list.Current(); got != "gamma" {
		t.Fatalf("refresh moved the cursor to %q, want gamma", got)
	}
	list.SetPattern("a")
	if list.Selected() != 0 {
		t.Fatalf("a new pattern left the cursor at %d, want the top", list.Selected())
	}
	list.Select(1)
	before, _ := list.Current()
	list.SetItems([]string{"zebra", "alpha", "gamma", "beta", "delta"})
	if got, _ := list.Current(); got != before {
		t.Fatalf("a refresh under a pattern moved the cursor from %q to %q", before, got)
	}
}

func TestARefreshKeepsTheItemUnderTheCursorInView(t *testing.T) {
	scenes := scenetest.For(t)
	list := base.NewList(base.ListConfig[string]{Items: []string{"a", "b", "c"}, Key: itself, Text: itself})
	scenes.Paint(1, 2, list)
	list.SetItems([]string{"x", "y", "z", "a", "b", "c"})
	if got := scenes.Paint(1, 2, list); !slices.Equal(got, []string{"z", "a"}) {
		t.Fatalf("the cursor's item moved to the fourth row and the window shows %q", got)
	}
}

func TestARefreshFollowsTheItemThroughASort(t *testing.T) {
	list := base.NewList(base.ListConfig[record]{
		Items: []record{{"three", 3}, {"one", 1}, {"two", 2}}, Key: func(r record) string { return r.name },
		SortColumns: []func(a, b record) int{func(a, b record) int { return a.size - b.size }},
	})
	list.SortBy(0)
	list.Select(2)
	list.SetItems([]record{{"zero", 0}, {"three", 3}, {"two", 2}, {"nine", 9}})
	if got, _ := list.Current(); got.name != "three" || list.Selected() != 2 {
		t.Fatalf("cursor on %q at row %d after replacement, want three on row 2", got.name, list.Selected())
	}
}
