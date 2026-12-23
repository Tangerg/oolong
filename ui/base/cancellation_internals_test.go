package base

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// waitingKeys has one key, "g", that names prefix and may still become a longer
// sequence. Cancelled runs when that wait is abandoned.
func waitingKeys(prefix, longer keymap.Action, cancelled func()) *keymap.Map {
	var keys keymap.Map
	keys.Bind(prefix, input.Chord{Rune: 'g'})
	keys.Bind(longer, input.Chord{Rune: 'g'}, input.Chord{Rune: 'g'})
	keys.SetResolver(func(time.Duration, func()) func() { return cancelled })
	return &keys
}

// begin leaves bindings waiting for the second key of a sequence.
func begin(t *testing.T, bindings *Bindings, cancelled func()) {
	t.Helper()
	bindings.SetMap(waitingKeys("prefix", "long", cancelled))
	if !bindings.Handle(input.Key{Rune: 'g'}) {
		t.Fatal("ambiguous prefix was not handled")
	}
}

func TestCompletionCancellationCannotAcceptASupersededOffer(t *testing.T) {
	completion := NewCompletion(CompletionConfig{})
	completion.Bindings().SetMap(waitingKeys(Accept, SelectNext, func() {
		completion.Offer(Token{Query: "new query"}, []Candidate{{Text: "new candidate"}})
	}))
	var accepted []string
	completion.SetAccept(func(candidate Candidate, token Token) {
		accepted = append(accepted, candidate.Text+":"+token.Query)
	})
	completion.Offer(Token{Query: "old query"}, []Candidate{{Text: "old candidate"}})
	if !completion.Bindings().Handle(input.Key{Rune: 'g'}) {
		t.Fatal("ambiguous prefix was not handled")
	}
	if !completion.Do(Accept) {
		t.Fatal("interrupted acceptance was not handled")
	}
	if len(accepted) != 0 || !completion.Open() {
		t.Fatalf("old acceptance survived replacement: accepted=%v open=%v", accepted, completion.Open())
	}
	if !completion.Do(Accept) || !slices.Equal(accepted, []string{"new candidate:new query"}) || completion.Open() {
		t.Fatalf("new acceptance = %v open=%v", accepted, completion.Open())
	}
}

func TestMatcherCancellationPreservesSceneFocus(t *testing.T) {
	scenes := scenetest.For(t)

	list := NewList(ListConfig[string]{})
	list.SetItems([]string{"one"})
	editor := NewEditor(EditorConfig{Initial: "text"})
	one := NewSelect(SelectConfig[string]{Items: Options("one")})
	many := NewMultiSelect(MultiSelectConfig[string]{Items: Options("one")})
	slider := NewSlider(SliderConfig{})
	button := NewButton(ButtonConfig{Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
		return scene.ActionResult[struct{}]{}, nil
	}})
	for _, test := range []struct {
		name    string
		control interface {
			Element() scene.Element
			Bindings() *Bindings
		}
	}{
		{"list", list}, {"editor", editor}, {"select", one}, {"multi", many}, {"slider", slider}, {"button", button},
	} {
		t.Run(test.name, func(t *testing.T) {
			element := test.control.Element()
			other := scene.NewElement(scene.ElementConfig{Focusable: func() bool { return true }})
			group := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: element}, {Element: other}}})
			root := scenes.Mount(group.Element())
			testcheck.NoError(t, element.RequestFocus())
			root.FlushNotifications()
			begin(t, test.control.Bindings(), func() {
				if err := element.RequestFocus(); err != nil {
					t.Error(err)
				}
			})
			testcheck.NoError(t, other.RequestFocus())
			root.FlushNotifications()
			if !element.Focused() {
				t.Fatal("old blur replaced cancellation's newer scene focus")
			}
		})
	}
}

func TestOptionReplacementCancelsAfterRestoringSelection(t *testing.T) {
	many := NewMultiSelect(MultiSelectConfig[string]{})
	many.SetItems(Options("a", "b"))
	many.Toggle()
	var observed []string
	begin(t, many.Bindings(), func() { observed = many.Taken() })
	many.SetItems(Options("b", "a"))
	if !slices.Equal(observed, []string{"a"}) || !slices.Equal(many.Taken(), observed) {
		t.Fatalf("cancellation saw an unfinished selection: observed=%v current=%v", observed, many.Taken())
	}
}

func TestCompletionDismissCancellationMayReopen(t *testing.T) {
	completion := NewCompletion(CompletionConfig{})
	completion.Offer(Token{Query: "old"}, []Candidate{{Text: "old"}})
	begin(t, completion.Bindings(), func() {
		completion.Offer(Token{Query: "new"}, []Candidate{{Text: "new"}})
	})
	if completion.Dismiss() {
		t.Fatal("superseded dismissal retained acceptance ownership")
	}
	current, ok := completion.Current()
	token, open := completion.Token()
	if !ok || !open || current.Text != "new" || token.Query != "new" {
		t.Fatalf("older dismissal replaced reopened completion: candidate=%+v token=%+v open=%v", current, token, open)
	}
}

func TestDerivedCollectionsCancelAfterTheirCompleteTransition(t *testing.T) {
	list := NewList(ListConfig[string]{
		Items: []string{"aa", "ab", "ba", "bb"}, Text: func(s string) string { return s },
		SortColumns: []func(string, string) int{strings.Compare},
	})
	for _, test := range []struct {
		name   string
		change func()
		cancel func()
		verify func() bool
	}{
		{
			name:   "pattern",
			change: func() { list.SetPattern("a") },
			cancel: func() { list.SetPattern("b"); list.Select(1) },
			verify: func() bool { return list.Pattern() == "b" && list.Selected() == 1 },
		},
		{
			name:   "sort",
			change: func() { list.SortBy(0) },
			cancel: func() { list.Select(0) },
			verify: func() bool { return list.Selected() == 0 },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			begin(t, list.Bindings(), test.cancel)
			test.change()
			if !test.verify() {
				t.Fatal("older derived-collection operation overwrote cancellation's completed transition")
			}
		})
	}
}

func TestCursorCancellationCannotContinueANewerSequence(t *testing.T) {
	list := NewList(ListConfig[string]{Items: []string{"a", "b"}})
	var keys keymap.Map
	keys.Bind("prefix", input.Chord{Rune: 'g'})
	keys.Bind("long", input.Chord{Rune: 'g'}, input.Chord{Rune: 'g'})
	keys.Bind("other", input.Chord{Rune: 'h'}, input.Chord{Rune: 'h'})
	list.Bindings().SetMap(&keys)
	keys.SetResolver(func(time.Duration, func()) func() {
		return func() { list.Bindings().Handle(input.Key{Rune: 'h'}) }
	})
	list.Bindings().Handle(input.Key{Rune: 'g'})
	list.Select(1)
	list.Bindings().Handle(input.Key{Rune: 'x'})
	if got := list.Bindings().matcher.Keys().String(); got != "h" {
		t.Fatalf("interrupted key replaced cancellation's sequence: %q", got)
	}
}

func TestCollectionReplacementPublishesBeforeMatcherCancellation(t *testing.T) {
	list := NewList(ListConfig[string]{})
	tabs := NewTabs(TabsConfig{})
	completion := NewCompletion(CompletionConfig{})
	tree := NewTree(TreeConfig[string]{})
	one := NewSelect(SelectConfig[string]{})
	many := NewMultiSelect(MultiSelectConfig[string]{})
	for _, test := range []struct {
		name     string
		set      func(string)
		current  func() string
		bindings *Bindings
	}{
		{"list", func(value string) { list.SetItems([]string{value}) }, func() string { return list.items[0] }, list.Bindings()},
		{"tabs", func(value string) { tabs.Set(Tab{Title: value}) }, func() string { return tabs.Items()[0].Title }, tabs.Bindings()},
		{"completion", func(value string) { completion.Offer(Token{}, []Candidate{{Label: value}}) }, func() string { return completion.list.items[0].Label }, completion.Bindings()},
		{"select", func(value string) { one.SetItems(Options(value)) }, func() string { return one.items[0].Label }, one.Bindings()},
		{"multi", func(value string) { many.SetItems(Options(value)) }, func() string { return many.items[0].Label }, many.Bindings()},
		{"tree", func(value string) { tree.SetItems([]string{value}) }, func() string { return tree.items[0] }, tree.Bindings()},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.set("initial")
			begin(t, test.bindings, func() { test.set("newest") })
			test.set("outer")
			if test.current() != "newest" {
				t.Fatalf("cancellation replacement overwritten: %q", test.current())
			}
		})
	}
}

func TestSemanticActivationReportsOnlyAnAcceptedCompletion(t *testing.T) {
	scenes := scenetest.For(t)

	completion := NewCompletion(CompletionConfig{})
	completion.Bindings().SetMap(waitingKeys(Accept, SelectNext, func() {
		completion.Offer(Token{}, []Candidate{{Text: "new"}})
	}))
	called := 0
	completion.SetAccept(func(Candidate, Token) { called++ })
	completion.Offer(Token{}, []Candidate{{Text: "old"}})
	r := scenes.Mount(completion.Element())
	completion.Bindings().Handle(input.Key{Rune: 'g'})
	address := CollectionIndex{ContentRevision: completion.list.contentRevision}
	result, err := r.Invoke(t.Context(), completion.Element().Target(), scene.ActionActivate, address)
	if err != nil || result.State != scene.Unchanged || called != 0 {
		t.Fatalf("receipt for a superseded candidate: %+v, %v, calls=%d", result, err, called)
	}
	address.ContentRevision = completion.list.contentRevision
	result, err = r.Invoke(t.Context(), completion.Element().Target(), scene.ActionActivate, address)
	if err != nil || result.State != scene.Applied || called != 1 {
		t.Fatalf("new offer: %+v, %v, calls=%d", result, err, called)
	}
}
