package base_test

import (
	"context"
	"errors"
	"fmt"
	"image"
	"runtime"
	"slices"
	"strings"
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

func TestAResetThatIsRefusedKeepsTheMatches(t *testing.T) {
	session := base.NewEditSession(base.EditSessionConfig{SingleLine: true})
	peer := base.NewEditor(base.EditorConfig{Session: session})
	var asked inquiries[string, base.Matches[string]]
	p := pickerOver(base.EditorConfig{Session: session}, base.ListConfig[string]{Text: itself}, asked.source)
	p.Query().Insert("a")
	asked.last().deliver(base.Matches[string]{Items: []string{"a1"}})
	peer.Element().ReadOnly(func() {
		if failure, _ := configurationFailure(p.Reset).(error); !errors.Is(failure, scene.ErrBusy) {
			t.Errorf("a reset while another editor of the query is read says %v", failure)
		}
	})
	if len(asked) != 1 || p.Query().Text() != "a" || !slices.Equal(shownItems(p.List()), []string{"a1"}) {
		t.Fatalf("%q shows %q after asking %q", p.Query().Text(), shownItems(p.List()), asked.queries())
	}
	p.Query().Insert("b")
	if !slices.Equal(asked.queries(), []string{"a", "ab"}) {
		t.Fatalf("asked %q", asked.queries())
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

	var told []bool
	p.List().Subscribe(func() { told = append(told, p.Pending()) })
	p.Query().Insert("a")
	if !p.Pending() || p.List().Len() != 0 || !state().State.Has(scene.StateBusy) {
		t.Fatalf("pending = %t with %q, state %v", p.Pending(), shownItems(p.List()), state().State)
	}
	failure := errors.New("only one directory could be read")
	asked.last().deliver(base.Matches[string]{Items: []string{"alpha"}, Err: failure})
	if p.Pending() || !slices.Equal(shownItems(p.List()), []string{"alpha"}) || state().State.Has(scene.StateBusy) {
		t.Fatalf("pending = %t with %q, state %v", p.Pending(), shownItems(p.List()), state().State)
	}
	if !slices.Equal(told, []bool{true, false}) {
		t.Fatalf("subscribers were told that matches are awaited = %t, want it first and not at the end", told)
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

func TestNoMatchOfTheQueryBeforeIsPickedWhileTheNextIsLookedUp(t *testing.T) {
	for _, test := range []struct {
		name   string
		during func(*base.List[string])
		want   string
	}{
		{"the order stays", func(*base.List[string]) {}, "b3"},
		{"the source sorts", func(l *base.List[string]) { l.SetSort(base.SortOrder{}) }, "b1"},
		{"the source ends the sort", func(l *base.List[string]) { l.ClearSort() }, "b2"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var asked inquiries[string, base.Matches[string]]
			var picked []string
			var p *base.Picker[string]
			p = picker(base.ListConfig[string]{
				Text: itself, SortColumns: []func(a, b string) int{strings.Compare},
				Act: func(_ context.Context, item string, _ keymap.Action) (scene.ActionState, error) {
					picked = append(picked, item)
					return scene.Applied, nil
				},
			}, func(ctx context.Context, query string, deliver func(base.Matches[string])) {
				if query == "ab" {
					test.during(p.List())
					if fill(t, p.List()); p.List().Len() != 0 {
						t.Errorf("the source still finds %q", shownItems(p.List()))
					}
				}
				asked.source(ctx, query, deliver)
			})
			p.List().SetSort(base.SortOrder{Descending: true})
			root, surface := scenetest.For(t).Mount(p.Element()), grid.NewSurface(20, 4)
			p.Query().Insert("a")
			asked.last().deliver(base.Matches[string]{Items: []string{"a1", "a2"}})
			root.Draw(surface.View())
			shown := base.CollectionIndex{ContentRevision: semanticRevision(t, root.Root, p.List().Element())}

			p.Query().Insert("b")
			fill(t, p.List())
			waiting := base.CollectionIndex{ContentRevision: semanticRevision(t, root.Root, p.List().Element())}
			for _, address := range []base.CollectionIndex{shown, waiting} {
				root.Handle(key(input.Enter))
				root.Handle(click(1, 1))
				root.Handle(input.Mouse{Action: input.MouseUp, Pos: image.Pt(1, 1)})
				_, err := root.Invoke(t.Context(), p.List().Element().Target(), scene.ActionActivate, address)
				if !p.Pending() || p.List().Len() != 0 || len(picked) != 0 || !errors.Is(err, scene.ErrUnavailable) {
					t.Fatalf("waiting = %t with %q, picked %q, activation says %v", p.Pending(), shownItems(p.List()), picked, err)
				}
				root.Draw(surface.View())
			}

			asked.last().deliver(base.Matches[string]{Items: []string{"b2", "b3", "b1"}})
			fill(t, p.List())
			root.Draw(surface.View())
			if root.Handle(key(input.Enter)); !slices.Equal(picked, []string{test.want}) {
				t.Fatalf("picked %q of %q, want %q", picked, shownItems(p.List()), test.want)
			}
		})
	}
}

func TestAMatchFoundAtOnceIsPublishedOnce(t *testing.T) {
	var p *base.Picker[string]
	p = picker(base.ListConfig[string]{
		Text: itself, SortColumns: []func(a, b string) int{strings.Compare},
	}, func(_ context.Context, _ string, deliver func(base.Matches[string])) {
		p.List().SetSort(base.SortOrder{})
		deliver(base.Matches[string]{Items: []string{"one", "two"}})
		p.List().SortBy(0)
	})
	root := semanticOwner(t, p.Element())
	var seen [][]string
	p.List().Subscribe(func() { seen = append(seen, shownItems(p.List())) })
	once := func(what string, change func()) {
		t.Helper()
		seen = nil
		if change(); len(seen) != 1 || !slices.Equal(seen[0], []string{"two", "one"}) {
			t.Fatalf("after %s subscribers saw %q, want the sorted matches alone", what, seen)
		}
	}
	once("an edit", func() { p.Query().Insert("a") })
	once("a refresh", p.Refresh)
	once("a reset", p.Reset)
	p.Query().Insert("b")
	testcheck.NoError(t, root.SetContent(scene.Element{}))
	root.FlushNotifications()
	once("a refresh off the screen", p.Refresh)
	once("a reset off the screen", p.Reset)
}

func TestOnlyItsSourceFillsAPickersList(t *testing.T) {
	var asked inquiries[string, base.Matches[string]]
	p := picker(base.ListConfig[string]{Items: []string{"to begin with"}, Text: itself}, asked.source)
	told := 0
	p.List().Subscribe(func() { told++ })
	still := func(want ...string) {
		t.Helper()
		before := told
		fill(t, p.List())
		for _, earlier := range asked[:max(len(asked)-1, 0)] {
			earlier.deliver(base.Matches[string]{Items: []string{"late"}})
		}
		if told != before || !slices.Equal(shownItems(p.List()), want) {
			t.Fatalf("shown are %q, want %q, and subscribers were told %d times", shownItems(p.List()), want, told-before)
		}
	}
	still("to begin with")
	p.Query().Insert("a")
	still()
	asked.last().deliver(base.Matches[string]{Items: []string{"a1"}})
	still("a1")
	p.Refresh()
	still()
	asked.last().deliver(base.Matches[string]{Items: []string{"a1", "a2"}})
	still("a1", "a2")
	p.Refresh()
	p.Stop()
	asked.last().deliver(base.Matches[string]{Items: []string{"unwanted"}})
	still()
}

func fill(t *testing.T, list *base.List[string]) {
	t.Helper()
	panicking(t, "base: the items of a picker's list come from its Source", func() { list.SetItems([]string{"filled in"}) })
}

func TestASearchThatPanicsLeavesNoMatchesOfAnotherQuery(t *testing.T) {
	var p *base.Picker[string]
	p = picker(base.ListConfig[string]{
		Text: itself, SortColumns: []func(a, b string) int{strings.Compare},
	}, func(_ context.Context, query string, deliver func(base.Matches[string])) {
		p.List().SortBy(0)
		if query != "ab" {
			deliver(base.Matches[string]{Items: []string{query}})
		}
		if query != "a" {
			panic("search failed")
		}
	})
	var seen []string
	p.List().Subscribe(func() { seen = shownItems(p.List()) })
	p.Query().Insert("a")
	panicking(t, "search failed", func() { p.Query().Insert("b") })
	if p.Pending() || p.List().Len() != 0 || len(seen) != 0 {
		t.Fatalf("pending = %t, %q is shown for another query, and subscribers saw %q", p.Pending(), shownItems(p.List()), seen)
	}
	panicking(t, "search failed", func() { p.Query().Insert("c") })
	if !slices.Equal(shownItems(p.List()), []string{"abc"}) || !slices.Equal(seen, []string{"abc"}) {
		t.Fatalf("what was found before the panic is %q, and subscribers saw %q", shownItems(p.List()), seen)
	}
}

func TestASourceThatChangesTheQueryKeepsTheNewerMatches(t *testing.T) {
	var asked inquiries[string, base.Matches[string]]
	var p *base.Picker[string]
	p = picker(base.ListConfig[string]{Text: itself}, func(ctx context.Context, query string, deliver func(base.Matches[string])) {
		asked.source(ctx, query, deliver)
		if query == "a" {
			p.Query().Insert("b")
			asked.last().deliver(base.Matches[string]{Items: []string{"newer"}})
		}
	})
	var seen [][]string
	p.List().Subscribe(func() { seen = append(seen, shownItems(p.List())) })
	p.Query().Insert("a")
	asked[0].deliver(base.Matches[string]{Items: []string{"older"}})
	if p.Pending() || !slices.Equal(asked.queries(), []string{"a", "ab"}) || !slices.Equal(shownItems(p.List()), []string{"newer"}) {
		t.Fatalf("pending = %t after asking %q, and %q is shown", p.Pending(), asked.queries(), shownItems(p.List()))
	}
	if len(seen) != 1 || !slices.Equal(seen[0], []string{"newer"}) {
		t.Fatalf("subscribers saw %q, want the newer matches alone", seen)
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
	leave(func() {})
	asked.last().deliver(base.Matches[string]{Items: []string{"abc"}})
	leave(func() {})
	if !slices.Equal(asked.queries(), []string{"a", "abc", "abc"}) || !slices.Equal(shownItems(p.List()), []string{"abc"}) {
		t.Fatalf("it asked %q and shows %q", asked.queries(), shownItems(p.List()))
	}
}

func TestNoMatchOfTheQueryBeforeIsLeftOffTheScreen(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*base.Picker[string])
	}{
		{"an edit", func(p *base.Picker[string]) { p.Query().Insert("b") }},
		{"an undo", func(p *base.Picker[string]) { p.Query().Undo() }},
		{"a change of the shared document", func(p *base.Picker[string]) { p.Query().Session().Reset("b") }},
		{"a reset", (*base.Picker[string]).Reset},
	} {
		t.Run(test.name, func(t *testing.T) {
			var asked inquiries[string, base.Matches[string]]
			var picked []string
			p := picker(base.ListConfig[string]{Text: itself, Act: func(_ context.Context, item string, _ keymap.Action) (scene.ActionState, error) {
				picked = append(picked, item)
				return scene.Applied, nil
			}}, asked.source)
			root := semanticOwner(t, p.Element())
			none := func(when string) {
				t.Helper()
				_, err := p.List().Request(t.Context(), 0, base.Activate)
				if p.List().Len() != 0 || len(picked) != 0 || !errors.Is(err, scene.ErrUnavailable) {
					t.Fatalf("%s %q is shown for %q, %q was picked, and the request says %v", when, shownItems(p.List()), p.Query().Text(), picked, err)
				}
			}
			p.Query().Insert("a")
			asked.last().deliver(base.Matches[string]{Items: []string{"a1"}})
			testcheck.NoError(t, root.SetContent(scene.Element{}))
			root.FlushNotifications()

			told := 0
			p.List().Subscribe(func() { told++ })
			p.Query().Session().Subscribe(func(base.ChangeMap) { none("while the change is told") })
			test.change(p)
			none("after the change")
			p.Query().MoveLineStart()
			if told != 1 {
				t.Fatalf("subscribers of the list were told %d times", told)
			}
			testcheck.NoError(t, root.SetContent(p.Element()))
			none("back on the screen")
			root.FlushNotifications()
			if asked.last().query != p.Query().Text() || !p.Pending() {
				t.Fatalf("it asked %q for %q, pending = %t", asked.queries(), p.Query().Text(), p.Pending())
			}
		})
	}
}

func TestAnEditOffTheScreenEndsTheSearchForTheOldText(t *testing.T) {
	var asked inquiries[string, base.Matches[string]]
	p := picker(base.ListConfig[string]{Text: itself}, asked.source)
	root := semanticOwner(t, p.Element())
	testcheck.NoError(t, root.SetContent(scene.Element{}))
	root.FlushNotifications()
	p.Refresh()
	p.Query().Insert("a")
	asked.last().deliver(base.Matches[string]{Items: []string{"for nothing"}})
	if asked.last().ended() == nil || p.Pending() || p.List().Len() != 0 {
		t.Fatalf("pending = %t, and %q is shown for %q", p.Pending(), shownItems(p.List()), p.Query().Text())
	}
}

// TestEveryShownMatchBelongsToThePresentQuery plays all sequences of four steps. A match
// names the question it was found for, so one that is left over gives itself away.
func TestEveryShownMatchBelongsToThePresentQuery(t *testing.T) {
	steps := []struct {
		name string
		take func(*searching)
	}{
		{"type", func(s *searching) { s.Query().Insert("a") }},
		{"undo", func(s *searching) { s.Query().Undo() }},
		{"reset", func(s *searching) { s.Reset() }},
		{"refresh", func(s *searching) { s.Refresh() }},
		{"stop", func(s *searching) { s.Stop() }},
		{"leave", func(s *searching) { testcheck.NoError(s.t, s.root.SetContent(scene.Element{})) }},
		{"return", func(s *searching) {
			s.root.FlushNotifications()
			testcheck.NoError(s.t, s.root.SetContent(s.Element()))
		}},
		{"flush", func(s *searching) { s.root.FlushNotifications() }},
		{"answer", func(s *searching) { s.answer(len(s.asked) - 1) }},
		{"answer late", func(s *searching) { s.answer(len(s.asked) - 2) }},
		{"fill", func(s *searching) { fill(s.t, s.List()) }},
	}
	for _, atOnce := range []bool{false, true} {
		for sequence := range len(steps) * len(steps) * len(steps) * len(steps) {
			s := newSearching(t, atOnce)
			for range 4 {
				step := steps[sequence%len(steps)]
				sequence /= len(steps)
				s.taken = append(s.taken, step.name)
				step.take(s)
				s.check()
			}
			s.finish()
		}
	}
}

type searching struct {
	*base.Picker[string]
	t     *testing.T
	root  *scene.Root
	asked []question
	begun uint64
	taken []string
}

type question struct {
	text     string
	revision uint64
	ended    func() error
	deliver  func(base.Matches[string])
}

const beforeAnyQuestion = "to begin with"

func newSearching(t *testing.T, atOnce bool) *searching {
	t.Helper()
	s := &searching{t: t}
	s.Picker = picker(base.ListConfig[string]{Items: []string{beforeAnyQuestion}, Text: itself}, func(ctx context.Context, text string, deliver func(base.Matches[string])) {
		s.asked = append(s.asked, question{text, s.Query().Revision(), ctx.Err, deliver})
		if s.List().Len() != 0 {
			t.Fatalf("after %q the source still finds %q", s.taken, shownItems(s.List()))
		}
		if atOnce {
			s.answer(len(s.asked) - 1)
		}
	})
	s.begun = s.Query().Revision()
	s.List().Subscribe(s.check)
	s.Query().Session().Subscribe(func(base.ChangeMap) { s.check() })
	root, err := scene.NewRoot(scene.RootConfig{Element: s.Element()})
	testcheck.NoError(t, err)
	s.root = root
	return s
}

func (s *searching) answer(at int) {
	s.t.Helper()
	if at < 0 {
		return
	}
	before, over := shownItems(s.List()), s.asked[at].ended() != nil
	s.asked[at].deliver(base.Matches[string]{Items: []string{s.match(at)}})
	if over && !slices.Equal(shownItems(s.List()), before) {
		s.t.Fatalf("after %q an answer to a question that is over shows %q", s.taken, shownItems(s.List()))
	}
}

func (s *searching) match(at int) string { return fmt.Sprintf("%d for %q", at, s.asked[at].text) }

func (s *searching) check() {
	s.t.Helper()
	var want string
	switch {
	case s.Pending():
	case len(s.asked) != 0 && s.asked[len(s.asked)-1].text == s.Query().Text():
		want = s.match(len(s.asked) - 1)
	case len(s.asked) == 0 && s.Query().Revision() == s.begun:
		want = beforeAnyQuestion
	}
	if shown := shownItems(s.List()); len(shown) != 0 && !slices.Equal(shown, []string{want}) {
		s.t.Fatalf("after %q the list shows %q for %q, pending = %t", s.taken, shown, s.Query().Text(), s.Pending())
	}
}

// finish checks that no search is owed.
func (s *searching) finish() {
	s.t.Helper()
	s.root.FlushNotifications()
	last := s.begun
	if len(s.asked) != 0 {
		last = s.asked[len(s.asked)-1].revision
	}
	if s.Element().Alive() && last != s.Query().Revision() {
		s.t.Fatalf("after %q nothing was looked up for %q", s.taken, s.Query().Text())
	}
	s.root.Close()
}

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
	p := picker(base.ListConfig[string]{
		Items: []string{"red", "blue"}, Text: itself, Key: itself, SortColumns: []func(a, b string) int{strings.Compare},
	}, nil)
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
	p.List().SetSort(base.SortOrder{Descending: true})
	if p.List().SetItems([]string{"blue", "red", "brown"}); p.List().Pattern() != "b" || !slices.Equal(shownItems(p.List()), []string{"brown", "blue"}) || p.List().Selected() != 1 {
		t.Fatalf("new items are narrowed by %q to %q, with the cursor on %d", p.List().Pattern(), shownItems(p.List()), p.List().Selected())
	}
}
