package base

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// Filter ranks items by fuzzy match and marks the matching characters. The caller
// supplies the pattern, for example with filter.SetPattern(editor.Controller().Text()).
// A nil item-text projection matches nothing. Source and pattern changes prepare
// matches before publication. A projection panic preserves the previous state,
// and reentering a setter panics. A Filter must not be copied after first use.
type Filter[T any] struct {
	element scene.Element

	// Ranked rows index this owned source. Both are published together.
	items []T
	same  func(a, b T) bool
	// text is what an item reads as, which is what the pattern is matched against. A
	// filter with none matches nothing, because there is nothing to match: an item is
	// whatever the caller says it is, and this cannot guess how to read one.
	text       func(item T) string
	rowPainter func(v grid.View, at int, item T, match fuzzy.Match, selected bool)

	pattern string

	list rows[fuzzy.Ranked]
}

type FilterConfig[T any] struct {
	// Row draws one of the items that matched: at is where it sits among the rows
	// on screen, match says which characters of its text answered the pattern, and
	// selected says whether it is the one under the cursor. It runs during drawing
	// and must be an observationally pure projection.
	Row  func(v grid.View, at int, item T, match fuzzy.Match, selected bool)
	Keys *keymap.Map
	// Activate chooses a match, as [ListConfig.Activate] does; at is its place
	// among the matches.
	Activate func(at int, item T)
	// Same reports whether two items are one item, so replacing the source keeps
	// the cursor on that item among the new matches. Nil, or an item that no longer
	// matches, puts the cursor at the top. A new pattern always does.
	Same func(a, b T) bool
}

func NewFilter[T any](config FilterConfig[T]) *Filter[T] {
	f := &Filter[T]{rowPainter: config.Row, same: config.Same}
	list := ListConfig[fuzzy.Ranked]{Keys: config.Keys}
	if config.Activate != nil {
		list.Activate = func(at int, got fuzzy.Ranked) { config.Activate(at, f.item(got)) }
	}
	f.list.configure(list, f.Element)
	return f
}

func (f *Filter[T]) Pattern() string { return f.pattern }

// SetPattern narrows the list, keeping the cursor at the top of what matched.
//
// The cursor goes to the top rather than staying where it was, because after a
// keystroke the rows under it are different rows: staying on the third one would
// leave the cursor on whatever happened to land there, which is how a reader picks
// something they did not mean.
func (f *Filter[T]) SetPattern(pattern string) {
	requireMutable(f.element)
	if pattern == f.pattern {
		return
	}
	pattern = strings.Clone(pattern)
	hits := f.matches(f.items, f.text, pattern)
	f.list.keys.Reset(func() {
		f.pattern = pattern
		f.replaceMatches(hits, 0)
	})
}

// SetItems copies the items and installs their text projection together. A nil
// projection matches nothing. The cursor follows the item identified by
// [FilterConfig.Same] or moves to the first match.
// The projection must be pure and stable until replaced. Reentering a setter
// panics. A panic leaves the previous source, projection, matches and cursor intact.
func (f *Filter[T]) SetItems(items []T, text func(item T) string) {
	f.setSource(f.pattern, items, text, f.same)
}

// Reset publishes a new pattern and source together, starting at the first
// match. Observers never see the new pattern applied to the old source.
func (f *Filter[T]) Reset(pattern string, items []T, text func(item T) string) {
	f.setSource(strings.Clone(pattern), items, text, nil)
}

func (f *Filter[T]) setSource(pattern string, items []T, text func(T) string, same func(T, T) bool) {
	requireMutable(f.element)
	items = slices.Clone(items)
	hits := f.matches(items, text, pattern)
	at := 0
	if current, ok := f.Current(); ok && same != nil {
		at = readProjection(f.Element(), func() int {
			return max(0, slices.IndexFunc(hits, func(hit fuzzy.Ranked) bool {
				return same(current, items[hit.Index])
			}))
		})
	}
	f.list.keys.Reset(func() {
		f.pattern = pattern
		f.items = items
		f.text = text
		f.replaceMatches(hits, at)
	})
}

// Items returns a copy of everything there is to choose from, matched or not.
func (f *Filter[T]) Items() []T {
	return slices.Clone(f.items)
}

func (f *Filter[T]) Len() int {
	return len(f.items)
}

func (f *Filter[T]) Matched() int {
	return f.list.Len()
}

// Subscribe observes completed changes to the matches or selection. The
// callback may read Current even when a new pattern cleared all matches.
func (f *Filter[T]) Subscribe(callback func()) func() {
	return f.list.Subscribe(callback)
}

// Selected is the row the cursor is on among the matches, or -1 when nothing
// matched.
func (f *Filter[T]) Selected() int {
	return f.list.Selected()
}

// Current is the item under the cursor and whether there is one.
func (f *Filter[T]) Current() (T, bool) {
	got, ok := f.list.Current()
	if !ok {
		var zero T
		return zero, false
	}
	return f.item(got), true
}

// PresentedCurrent applies [List.PresentedCurrent] to the ranked matches.
func (f *Filter[T]) PresentedCurrent() (T, bool) {
	if hit, ok := f.list.PresentedCurrent(); ok {
		return f.item(hit), true
	}
	var zero T
	return zero, false
}

func (f *Filter[T]) item(hit fuzzy.Ranked) T { return f.items[hit.Index] }

// Hit returns the index among ranked matches at point in the filter's local
// coordinates, in the same order as Selected and Row, not the source Items order.
// It uses [List.Hit]'s complete-frame contract. Changing the pattern or source
// invalidates hits until the new matches are drawn. Hit changes no filter state.
func (f *Filter[T]) Hit(point image.Point) (int, bool) {
	return f.list.Hit(point)
}

// Select moves the cursor to one of the matches, clamped to them.
func (f *Filter[T]) Select(at int) {
	f.list.Select(at)
}

func (f *Filter[T]) Scroll() *Scroll { return f.list.Scroll() }

// Handle answers the keys, the wheel and a press that move the cursor. What narrows
// the list is not an event here: it is [Filter.SetPattern], because the pattern is
// typed somewhere this does not own.
func (f *Filter[T]) Handle(ev input.Event) bool {
	requireMutable(f.element)
	return f.list.Handle(ev)
}

func (f *Filter[T]) Do(action keymap.Action) bool {
	return f.list.Do(action)
}

func (f *Filter[T]) focusChanged(has bool) { f.list.focusChanged(has) }

func (f *Filter[T]) Focused() bool { return f.list.Focused() }

func (f *Filter[T]) HeightForWidth(int) int { return f.list.Len() }

func (f *Filter[T]) Draw(v scene.Frame) {
	f.list.DrawRows(v, f.row)
}

func (f *Filter[T]) row(v grid.View, at int, got fuzzy.Ranked, selected bool) {
	if f.rowPainter != nil {
		got.Match.At = slices.Clone(got.Match.At)
		f.rowPainter(v, at, f.item(got), got.Match, selected)
	}
}

// replaceMatches installs ranked matches with the cursor at at. A cursor kept on
// the same item keeps it in view; one sent to the top shows the best matches.
func (f *Filter[T]) replaceMatches(hits []fuzzy.Ranked, at int) {
	f.list.installItems(hits, at)
	if at == 0 {
		f.list.scroll.toTop()
	}
	f.list.notifyChange()
}

// Preparation borrows complete inputs and leaves the last publication readable.
func (f *Filter[T]) matches(items []T, project func(T) string, pattern string) []fuzzy.Ranked {
	if project == nil {
		return nil
	}
	return readProjection(f.Element(), func() []fuzzy.Ranked { return fuzzy.FilterFunc(pattern, items, project) })
}

func (f *Filter[T]) Row() func(grid.View, int, T, fuzzy.Match, bool) { return f.rowPainter }

func (f *Filter[T]) SetRow(value func(grid.View, int, T, fuzzy.Match, bool)) {
	setting.Replace(f.element, &f.rowPainter, value)
}

func (f *Filter[T]) Keys() *keymap.Map { return f.list.Keys() }

// KeysFor is what the effective key map binds to action, defaults included.
func (f *Filter[T]) KeysFor(action keymap.Action) []input.Keys { return f.list.KeysFor(action) }

func (f *Filter[T]) SetKeys(keys *keymap.Map) { f.list.SetKeys(keys) }

func (f *Filter[T]) Element() scene.Element {
	if f.element.IsZero() {
		f.element = scene.NewElement(scene.ElementConfig{
			Measure: layout.MeasureRows(f.HeightForWidth), Paint: f.Draw,
			Handle: func(e scene.Event) scene.EventResult {
				return partEvent(e, f.Handle, &f.list.geometry, &f.list.pointer.geometry)
			}, Focusable: func() bool { return true }, FocusChanged: f.focusChanged,
			Content: f.list.contentVersion,
			Semantics: func() scene.Semantic {
				return scene.Semantic{Role: scene.RoleList, Name: f.Pattern(), Value: strconv.Itoa(f.Selected())}
			}, Actions: append(collectionActions(&f.list, f.item), collectionActivateAction(&f.list), f.patternAction()),
		})
		f.list.adopt(f.element)
	}
	return f.element
}
