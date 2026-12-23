package base_test

import (
	"context"
	"errors"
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

// picker lays a query out above its matches, and beside below them.
func picker(config base.ListConfig[string], source func(context.Context, string, func(base.Matches[string])), beside ...scene.Element) *base.Picker[string] {
	query, list := base.NewEditor(base.EditorConfig{SingleLine: true}), base.NewList(config)
	items := []scene.Item{{Element: query.Element(), Size: layout.Fixed(1)}, {Element: list.Element(), Size: layout.Fixed(3)}}
	for _, element := range beside {
		items = append(items, scene.Item{Element: element, Size: layout.Fixed(1)})
	}
	return base.NewPicker(base.PickerConfig[string]{
		Query: query, List: list, Source: source,
		Content: scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: items}).Element(),
	})
}

func TestTheQueryKeepsTheKeyboardWhileItsListIsWorked(t *testing.T) {
	var picked, pressed []string
	button := base.NewButton(base.ButtonConfig{Label: "help", Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
		pressed = append(pressed, "help")
		return scene.ActionResult[struct{}]{State: scene.Applied}, nil
	}})
	p := picker(base.ListConfig[string]{
		Items: []string{"red", "blue", "black"}, Text: itself,
		Act: func(_ context.Context, item string, _ keymap.Action) (scene.ActionState, error) {
			picked = append(picked, item)
			return scene.Applied, nil
		},
	}, nil, button.Element())
	root := scenetest.For(t).Mount(p.Element())
	send := func(event input.Event) {
		root.Draw(grid.NewSurface(20, 5).View())
		root.Handle(event)
	}

	send(input.Key{Code: input.Character, Rune: 'b'})
	send(key(input.Down))
	send(key(input.Home))
	if at := p.Query().Cursor(); at.Byte != 0 || p.List().Selected() != 1 {
		t.Fatalf("home moved the list to %d and left the caret at %d", p.List().Selected(), at.Byte)
	}
	send(key(input.Enter))
	if send(click(1, 1)); p.List().Selected() != 0 || !p.Query().Element().Focused() || !slices.Equal(picked, []string{"black"}) {
		t.Fatalf("picked %q, then a click selected %d with the query focused = %t", picked, p.List().Selected(), p.Query().Element().Focused())
	}

	// What stands beside the query keeps the keys typed at it.
	testcheck.NoError(t, button.Element().RequestFocus())
	send(key(input.Enter))
	if len(picked) != 1 || len(pressed) != 1 {
		t.Fatalf("enter on the button picked %q and pressed %q", picked, pressed)
	}
}

func TestResetStartsASearchThatUndoCannotLeave(t *testing.T) {
	local := picker(base.ListConfig[string]{Items: []string{"red", "blue", "black"}, Text: itself}, nil)
	local.Query().Insert("b")
	local.List().Select(1)
	local.Reset()
	local.Query().Undo()
	if !local.Query().Empty() || local.List().Shown() != 3 || local.List().Selected() != 0 {
		t.Fatalf("the previous search came back: %q shows %q", local.Query().Text(), shownItems(local.List()))
	}
	local.List().Select(2)
	if local.Reset(); local.List().Selected() != 0 {
		t.Fatal("a search that was already empty did not start at the first row")
	}

	var asked inquiries[string, base.Matches[string]]
	asking := picker(base.ListConfig[string]{Text: itself}, asked.source)
	if len(asked) != 0 {
		t.Fatalf("asked %q before anyone searched", asked.queries())
	}
	asking.Reset()
	asking.Query().Insert("b")
	asking.Reset()
	asking.Refresh()
	if !slices.Equal(asked.queries(), []string{"", "b", "", ""}) {
		t.Fatalf("asked %q, want each search once", asked.queries())
	}
}

func TestAPickerShowsWhatItsLatestQueryFound(t *testing.T) {
	var asked inquiries[string, base.Matches[string]]
	p := picker(base.ListConfig[string]{Items: []string{"from before"}, Text: itself}, asked.source)
	root := semanticOwner(t, p.Element())
	state := func() scene.Semantic {
		t.Helper()
		observed, err := root.Observe(scene.Query{Root: p.List().Element().Target()})
		if err != nil || len(observed.Nodes) == 0 {
			t.Fatalf("observe: %+v, %v", observed, err)
		}
		return observed.Nodes[0].Semantic
	}

	p.Query().Insert("a")
	if !p.Pending() || p.List().Len() != 0 || !state().State.Has(scene.StateBusy) {
		t.Fatalf("pending = %t with %q, state %v", p.Pending(), shownItems(p.List()), state().State)
	}
	failure := errors.New("only one directory could be read")
	asked.last().deliver(base.Matches[string]{Items: []string{"alpha"}, Err: failure})
	if p.Pending() || !slices.Equal(shownItems(p.List()), []string{"alpha"}) || state().State.Has(scene.StateBusy) {
		t.Fatalf("pending = %t with %q, state %v", p.Pending(), shownItems(p.List()), state().State)
	}
	if !errors.Is(p.List().Error(), failure) || !state().State.Has(scene.StateInvalid) {
		t.Fatalf("the failure is not shown: %v, %+v", p.List().Error(), state())
	}

	p.Query().Insert("b")
	if p.List().Error() != nil {
		t.Fatalf("a new search still shows %v", p.List().Error())
	}
	asked.last().deliver(base.Matches[string]{Items: []string{"blue", "ab"}, Pattern: "ab"})
	if got := shownItems(p.List()); !slices.Equal(got, []string{"ab"}) {
		t.Fatalf("the pattern left %q", got)
	}
}

func TestAMatchFoundAtOnceIsPublishedOnce(t *testing.T) {
	p := picker(base.ListConfig[string]{Text: itself}, func(_ context.Context, query string, deliver func(base.Matches[string])) {
		deliver(base.Matches[string]{Items: []string{query}})
	})
	var seen [][]string
	p.List().Subscribe(func() { seen = append(seen, shownItems(p.List())) })
	p.Query().Insert("a")
	if len(seen) != 1 || !slices.Equal(seen[0], []string{"a"}) {
		t.Fatalf("subscribers saw %q, want the matches alone", seen)
	}
}

func TestAPickerOffTheScreenGivesUpItsLookup(t *testing.T) {
	var asked inquiries[string, base.Matches[string]]
	p := picker(base.ListConfig[string]{Text: itself}, asked.source)
	root := semanticOwner(t, p.Element())
	p.Reset()
	shown := root.Progress().ModelRevision
	p.Stop()
	if asked.last().ended() == nil || p.Pending() || root.Progress().ModelRevision == shown {
		t.Fatal("a stopped picker still waits, or still says so")
	}
	p.Reset()
	testcheck.NoError(t, root.SetContent(scene.NewElement(scene.ElementConfig{})))
	root.FlushNotifications()
	if asked.last().ended() == nil || p.Pending() {
		t.Fatal("a picker taken off the screen still waits")
	}
}

func TestOnlyTheQueryNarrowsAPickersList(t *testing.T) {
	p := picker(base.ListConfig[string]{Items: []string{"red", "blue"}, Text: itself}, nil)
	root := semanticOwner(t, p.Element())
	if _, err := root.Invoke(t.Context(), p.List().Element().Target(), scene.ActionFill, "b"); !errors.Is(err, scene.ErrUnavailable) || p.List().Shown() != 2 {
		t.Fatalf("the list was narrowed behind its query: %v, %q", err, shownItems(p.List()))
	}
	if _, err := root.Invoke(t.Context(), p.Query().Element().Target(), scene.ActionFill, "b"); err != nil || !slices.Equal(shownItems(p.List()), []string{"blue"}) {
		t.Fatalf("the query did not narrow the list: %v, %q", err, shownItems(p.List()))
	}
}
