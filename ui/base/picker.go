package base

import (
	"context"

	"github.com/Tangerg/oolong/ui/core/scene"
)

// Picker is a search: a query the reader types and the list of what it matches. The
// query keeps the keyboard, and the list answers the keys bound to it before the query
// does. The caller decides where both are drawn. Construct it with [NewPicker].
type Picker[T any] struct {
	query    *Editor
	list     *List[T]
	lookup   *Lookup[string, Matches[T]]
	group    *scene.Group
	follower *follower
	// searched is the revision of the query Source was last asked about. Nil once that
	// search was given up because the picker had left the screen.
	searched *uint64
}

// Matches is what a [Picker] found for a query.
type Matches[T any] struct {
	Items []T
	// Pattern narrows and ranks Items as [List.SetPattern] does. Empty shows all of
	// them in the order they came.
	Pattern string
	// Err is shown below whatever Items there are.
	Err error
}

type PickerConfig[T any] struct {
	Query *Editor
	// List shows the matches and is not focusable from here on. Until it is given a key
	// map it reads [DefaultPickerKeys]. The query decides its pattern, so setting one
	// panics.
	List *List[T]
	// Content is Query and List as the caller lays them out, and whatever stands beside
	// them.
	Content scene.Element
	// Source finds the matches for a query on the terms of [LookupConfig].Source. The
	// list is empty while one is awaited. Without a Source the query narrows the items
	// the list has, beginning with the text it has already.
	Source func(ctx context.Context, query string, deliver func(Matches[T]))
}

// NewPicker panics without a Query or List, for a List that is already on screen, or
// for Content that is empty or belongs to another scene relation. Source is not asked
// before the first edit, [Picker.Reset] or [Picker.Refresh]. Edits made while the picker
// is off the screen wait for its return.
func NewPicker[T any](config PickerConfig[T]) *Picker[T] {
	if config.Query == nil || config.List == nil {
		panic("base: a picker needs Query and List")
	}
	p := &Picker[T]{query: config.Query, list: config.List}
	if config.Source != nil {
		p.lookup = NewLookup(LookupConfig[string, Matches[T]]{
			Source: config.Source, Answered: func(_ string, found Matches[T]) { p.show(found) },
		})
	}
	p.group = scene.NewGroup(scene.GroupConfig{
		Overlay: true, Items: []scene.Item{{Element: config.Content}},
		Element: scene.ElementConfig{Shortcut: p.answer, Attached: p.follow, Detached: p.suspend},
	})
	p.list.element.SetFocusable(nil)
	p.list.keys.defaults, p.list.awaiting = pickerKeys, p.Pending
	p.follower = p.query.followers.add(p.list.element, nil, p.follow)
	p.searched = new(p.query.Revision())
	p.follow()
	return p
}

func (p *Picker[T]) Element() scene.Element { return p.group.Element() }

func (p *Picker[T]) Query() *Editor { return p.query }

func (p *Picker[T]) List() *List[T] { return p.list }

// Pending reports whether the matches for the query are still being looked up. Until
// they are, the list tells assistive clients that it is busy.
func (p *Picker[T]) Pending() bool {
	_, waiting := p.lookup.Pending()
	return waiting
}

// Reset starts a new search from an empty query, whose undo history does not lead back
// to the previous one.
func (p *Picker[T]) Reset() {
	requireMutable(p.list.element)
	p.searched = nil
	p.query.Session().Reset("")
	switch {
	case p.lookup == nil:
		p.list.navigate(SelectFirst)
	case p.searched == nil:
		// Off the screen the picker does not follow its query, but this was asked for.
		p.search()
	}
}

// Refresh asks Source about the same query again, after a change to what it searches.
// Without a Source there is nothing to ask: the list narrows new items by itself.
func (p *Picker[T]) Refresh() {
	requireMutable(p.list.element)
	if p.lookup != nil {
		p.search()
	}
}

// Stop gives up on the matches being looked up.
func (p *Picker[T]) Stop() {
	requireMutable(p.list.element)
	if p.Pending() {
		p.lookup.Stop()
		p.list.element.Invalidate()
	}
}

// suspend gives up a search whose matches nobody can see, for the picker to make again
// when it is back on the screen.
func (p *Picker[T]) suspend() {
	if p.Pending() {
		p.searched = nil
		p.Stop()
	}
}

// follow brings the list in line with the query, whatever has changed about it.
func (p *Picker[T]) follow() {
	switch {
	case p.lookup == nil:
		p.list.narrow(p.query.Text())
	case removed(p.Element()) || p.searched != nil && *p.searched == p.query.Revision():
	default:
		p.search()
	}
}

func (p *Picker[T]) search() {
	p.searched = new(p.query.Revision())
	// A Source that delivers before it returns replaces the earlier matches itself. No
	// other may leave them beside a query they are not for, even by panicking.
	earlier := p.list.contentRevision
	defer func() {
		if p.list.contentRevision == earlier {
			p.show(Matches[T]{})
		}
	}()
	p.lookup.Ask(p.query.Text())
}

func (p *Picker[T]) show(found Matches[T]) {
	requireMutable(p.list.element)
	p.list.feedback.settle(found.Err)
	p.list.restart(found.Pattern, found.Items)
}

// answer passes the list the keys typed at the query. Those typed at a control beside
// it stay there.
func (p *Picker[T]) answer(event scene.Event) scene.EventResult {
	if !p.query.element.Focused() {
		return scene.EventResult{}
	}
	return p.list.keys.Answer(event)
}
