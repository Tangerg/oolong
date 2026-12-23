package base_test

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"testing"
	"weak"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func picker(config base.ListConfig[string], source func(context.Context, string, func(base.Matches[string])), beside ...scene.Element) *base.Picker[string] {
	return pickerOver(base.EditorConfig{SingleLine: true}, config, source, beside...)
}

// pickerOver lays a query out above its matches, and beside below them.
func pickerOver(over base.EditorConfig, config base.ListConfig[string], source func(context.Context, string, func(base.Matches[string])), beside ...scene.Element) *base.Picker[string] {
	query, list := base.NewEditor(over), base.NewList(config)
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

func TestAPickerBeginsWithTheTextOfItsQuery(t *testing.T) {
	colours := base.ListConfig[string]{Items: []string{"red", "blue"}, Text: itself}
	var picked []string
	local := colours
	local.Act = func(_ context.Context, item string, _ keymap.Action) (scene.ActionState, error) {
		picked = append(picked, item)
		return scene.Applied, nil
	}
	prefilled := base.EditorConfig{Initial: "blue", SingleLine: true}
	p := pickerOver(prefilled, local, nil)
	if !slices.Equal(shownItems(p.List()), []string{"blue"}) {
		t.Fatalf("searching for blue shows %q", shownItems(p.List()))
	}
	root := scenetest.For(t).Mount(p.Element())
	root.Draw(grid.NewSurface(20, 4).View())
	if root.Handle(key(input.Enter)); !slices.Equal(picked, []string{"blue"}) {
		t.Fatalf("enter picked %q", picked)
	}

	// The matches can have been found before the picker was made.
	var asked inquiries[string, base.Matches[string]]
	p = pickerOver(prefilled, colours, asked.source)
	scenetest.For(t).Mount(p.Element())
	if len(asked) != 0 || p.List().Shown() != 2 {
		t.Fatalf("before the first edit it asked %q and shows %q", asked.queries(), shownItems(p.List()))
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

func TestASearchThatPanicsLeavesNoMatchesOfAnotherQuery(t *testing.T) {
	p := picker(base.ListConfig[string]{Text: itself}, func(_ context.Context, query string, deliver func(base.Matches[string])) {
		if query != "ab" {
			deliver(base.Matches[string]{Items: []string{query}})
		}
		if query != "a" {
			panic("search failed")
		}
	})
	p.Query().Insert("a")
	panicking(t, "search failed", func() { p.Query().Insert("b") })
	if p.Pending() || p.List().Len() != 0 {
		t.Fatalf("pending = %t, and %q is shown for another query", p.Pending(), shownItems(p.List()))
	}
	panicking(t, "search failed", func() { p.Query().Insert("c") })
	if !slices.Equal(shownItems(p.List()), []string{"abc"}) {
		t.Fatalf("what was found before the panic is %q", shownItems(p.List()))
	}
}

func TestAStoppedPickerSaysSo(t *testing.T) {
	var asked inquiries[string, base.Matches[string]]
	p := picker(base.ListConfig[string]{Text: itself}, asked.source)
	root := semanticOwner(t, p.Element())
	p.Reset()
	shown := root.Progress().ModelRevision
	p.Stop()
	if asked.last().ended() == nil || p.Pending() || root.Progress().ModelRevision == shown {
		t.Fatal("a stopped picker still waits, or still says so")
	}
}

func TestAPickerOffTheScreenSearchesOnItsReturn(t *testing.T) {
	var asked inquiries[string, base.Matches[string]]
	p := picker(base.ListConfig[string]{Text: itself}, asked.source)
	root := semanticOwner(t, p.Element())
	leave := func(during func()) {
		t.Helper()
		testcheck.NoError(t, root.SetContent(scene.Element{}))
		root.FlushNotifications()
		if p.Pending() || asked.last().ended() == nil {
			t.Fatal("a picker taken off the screen still waits")
		}
		before := len(asked)
		if during(); len(asked) != before {
			t.Fatalf("off the screen it asked %q", asked.queries()[before:])
		}
		testcheck.NoError(t, root.SetContent(p.Element()))
		root.FlushNotifications()
	}
	p.Query().Insert("a")
	leave(func() {
		p.Query().Insert("b")
		p.Query().Insert("c")
	})
	if !slices.Equal(asked.queries(), []string{"a", "abc"}) || !p.Pending() {
		t.Fatalf("after two edits it came back asking %q", asked.queries())
	}
	// The query is the same, but nobody has heard the answer yet.
	leave(func() {})
	asked.last().deliver(base.Matches[string]{Items: []string{"abc"}})
	leave(func() {})
	if !slices.Equal(asked.queries(), []string{"a", "abc", "abc"}) || !slices.Equal(shownItems(p.List()), []string{"abc"}) {
		t.Fatalf("it asked %q and shows %q", asked.queries(), shownItems(p.List()))
	}
}

// A dialog can have its matches before it opens.
func TestAPickerOffTheScreenSearchesWhenItIsToldTo(t *testing.T) {
	var asked inquiries[string, base.Matches[string]]
	p := picker(base.ListConfig[string]{Text: itself}, asked.source)
	root := semanticOwner(t, p.Element())
	testcheck.NoError(t, root.SetContent(scene.Element{}))
	root.FlushNotifications()
	p.Reset()
	p.Refresh()
	asked.last().deliver(base.Matches[string]{Items: []string{"ready"}})
	testcheck.NoError(t, root.SetContent(p.Element()))
	root.FlushNotifications()
	if len(asked) != 2 || !slices.Equal(shownItems(p.List()), []string{"ready"}) {
		t.Fatalf("it asked %q and opens with %q", asked.queries(), shownItems(p.List()))
	}
}

func TestADocumentKeepsNoPickerThatIsGone(t *testing.T) {
	session := base.NewEditSession(base.EditSessionConfig{SingleLine: true})
	asked := 0
	gone := func() weak.Pointer[base.Picker[string]] {
		p := pickerOver(base.EditorConfig{Session: session}, base.ListConfig[string]{Text: itself}, func(context.Context, string, func(base.Matches[string])) { asked++ })
		root, err := scene.NewRoot(scene.RootConfig{Element: p.Element()})
		testcheck.NoError(t, err)
		p.Refresh()
		root.Close()
		session.Reset("still reachable")
		return weak.Make(p)
	}()
	runtime.GC()
	if session.Reset("collected"); gone.Value() != nil || asked != 1 {
		t.Fatalf("it is still there = %t, and searched %d times", gone.Value() != nil, asked)
	}
	runtime.KeepAlive(session)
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
	const refused = "base: the pattern of a picker's list follows its query"
	panicking(t, refused, func() { p.List().SetPattern("r") })
	panicking(t, refused, func() { p.List().Reset("r", []string{"green"}) })
	if p.List().SetItems([]string{"red", "blue", "brown"}); p.List().Pattern() != "b" || p.List().Shown() != 2 {
		t.Fatalf("new items are narrowed by %q to %q", p.List().Pattern(), shownItems(p.List()))
	}
}
