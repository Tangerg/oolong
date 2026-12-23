package base

import (
	"context"

	"github.com/Tangerg/oolong/ui/core/scene"
)

// Picker is a search: a query and the list of its matches. The query has the keyboard, but
// a key that the list binds goes to the list first. The caller decides where both are
// drawn. Create it with [NewPicker].
type Picker[T any] struct {
	query    *Editor
	list     *List[T]
	lookup   *Lookup[string, Matches[T]]
	group    *scene.Group
	follower *follower
	// searched is the revision of the query that Source was last asked about. It is nil if
	// that search was given up because the picker left the screen.
	searched *uint64
}

type Matches[T any] struct {
	Items []T
	// Pattern filters and ranks Items, as [List.SetPattern] does. If it is empty, all of
	// them are shown in the given order.
	Pattern string
	// Err is shown below the items.
	Err error
}

type PickerConfig[T any] struct {
	Query *Editor
	// List must not be on the screen yet. It can no longer take the focus, uses
	// [DefaultPickerKeys] until it has a key map, and gets its pattern from the query.
	List *List[T]
	// Content contains Query and List, laid out by the caller.
	Content scene.Element
	// Source finds the matches for a query, as in [LookupConfig]. The list is empty until
	// they arrive. Without a Source the query filters the items of the list, starting with
	// its present text.
	Source func(ctx context.Context, query string, deliver func(Matches[T]))
}

// NewPicker panics without Query or List, for a List that is on the screen, and for Content
// that is empty or mounted elsewhere. Source is first asked after an edit, by
// [Picker.Reset] or by [Picker.Refresh]. An edit made while the picker is off the screen
// takes effect when it returns.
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

// Pending reports whether the matches are still awaited. Until then the list is busy for
// assistive clients.
func (p *Picker[T]) Pending() bool {
	_, waiting := p.lookup.Pending()
	return waiting
}

// Reset starts a new search with an empty query. Undo does not bring the old one back.
func (p *Picker[T]) Reset() {
	requireMutable(p.list.element)
	p.searched = nil
	p.query.Session().Reset("")
	switch {
	case p.lookup == nil:
		p.list.navigate(SelectFirst)
	case p.searched == nil:
		// Off the screen, follow has not searched for the new query.
		p.search()
	}
}

// Refresh asks Source again about the same query, for example after its data has changed.
// Without a Source it does nothing.
func (p *Picker[T]) Refresh() {
	requireMutable(p.list.element)
	if p.lookup != nil {
		p.search()
	}
}

func (p *Picker[T]) Stop() {
	requireMutable(p.list.element)
	if p.Pending() {
		p.lookup.Stop()
		p.list.element.Invalidate()
	}
}

// suspend gives up a search that nobody can see. follow repeats it when the picker is back
// on the screen.
func (p *Picker[T]) suspend() {
	if p.Pending() {
		p.searched = nil
		p.Stop()
	}
}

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
	// Matches delivered by now have replaced the earlier ones. If there are none, even
	// because Source panicked, clear the list, whose items belong to another query.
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

// answer leaves keys alone that are typed at another control in Content.
func (p *Picker[T]) answer(event scene.Event) scene.EventResult {
	if !p.query.element.Focused() {
		return scene.EventResult{}
	}
	return p.list.keys.Answer(event)
}
