package kit

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// PickerConfig combines a one-line search field, ranked choices and an optional
// single-row footer. Without Source, the query locally ranks the supplied items.
type PickerConfig[T any] struct {
	Scope       *ThemeScope
	Glyphs      Glyphs
	Placeholder string
	Filter      base.FilterConfig[T]
	Text        func(T) string
	// Source runs on Reset and query edits. Deliver once on the UI owner.
	// Use an empty pattern for pre-ranked items, or supply a local filter.
	// The returned cancellation runs on supersession or Stop while pending.
	Source func(query string, deliver func(pattern string, items []T, err error)) func()
	// Status observes a pending request, or its accepted result or error.
	Status func(pending bool, err error)
	Cancel func()
	Footer scene.Element
}

// Picker keeps editing focus on the query while routing navigation and
// activation to the matches. Its source and selection live in Filter.
type Picker[T any] struct {
	query         *base.Editor
	filter        *base.Filter[T]
	text          func(T) string
	cancel        func()
	group         *scene.Group
	source        func(string, func(string, []T, error)) func()
	status        func(bool, error)
	request       *byte
	cancelRequest func()
}

func NewPicker[T any](cfg PickerConfig[T]) *Picker[T] {
	editor := NewEditor(EditorConfig{
		Behavior: base.EditorConfig{SingleLine: true, Placeholder: cfg.Placeholder},
		Scope:    cfg.Scope, Glyphs: cfg.Glyphs, Prompt: cfg.Glyphs.Marker + " ",
	})
	p := &Picker[T]{query: editor.Controller(), filter: base.NewFilter(cfg.Filter), text: cfg.Text, cancel: cfg.Cancel}
	p.source, p.status = cfg.Source, cfg.Status
	p.query.Session().Subscribe(func(base.ChangeMap) { p.refresh() })
	p.filter.Element().SetFocusable(func() bool { return false })
	items := []scene.Item{{Element: editor.Element(), Size: layout.Fixed(1)}, {Element: p.filter.Element(), Size: layout.Flex(1)}}
	if !cfg.Footer.IsZero() {
		items = append(items, scene.Item{Element: cfg.Footer, Size: layout.Fixed(1)})
	}
	p.group = scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: items, Element: scene.ElementConfig{Preview: func(event scene.Event) scene.EventResult {
		key, ok := event.Input().(input.Key)
		return event.Result(ok && p.HandleKey(key))
	}}})
	return p
}
func (p *Picker[T]) Element() scene.Element  { return p.group.Element() }
func (p *Picker[T]) Query() *base.Editor     { return p.query }
func (p *Picker[T]) Filter() *base.Filter[T] { return p.filter }
func (p *Picker[T]) SetItems(items []T)      { p.filter.SetItems(items, p.text) }
func (p *Picker[T]) Current() (T, bool)      { return p.filter.Current() }

// Reset starts a new query without exposing the previous search through undo.
func (p *Picker[T]) Reset() {
	empty := p.query.Empty()
	p.query.Session().Reset("")
	if p.source == nil {
		p.filter.Select(0)
	} else if empty {
		p.refresh()
	}
}

// Stop revokes the current lookup before cancellation can reenter the picker.
// Call Stop on dismissal. A new Reset or query edit starts another lookup.
func (p *Picker[T]) Stop() {
	cancel := p.cancelRequest
	p.request, p.cancelRequest = nil, nil
	if cancel != nil {
		cancel()
	}
}

func (p *Picker[T]) refresh() {
	query := p.query.Text()
	if p.source == nil {
		p.filter.SetPattern(query)
		return
	}
	request := new(byte)
	cancel := p.cancelRequest
	p.request, p.cancelRequest = request, nil
	if cancel != nil {
		cancel()
	}
	if p.request != request {
		return
	}
	delivered := false
	stop := p.source(query, func(pattern string, items []T, err error) {
		if p.request != request || delivered {
			return
		}
		delivered = true
		p.cancelRequest = nil
		if err != nil {
			items = nil
		}
		p.filter.Reset(pattern, items, p.text)
		if p.request == request && p.status != nil {
			p.status(false, err)
		}
	})
	if delivered {
		return
	}
	if p.request != request {
		if stop != nil {
			stop()
		}
		return
	}
	p.cancelRequest = stop
	p.filter.Reset("", nil, p.text)
	if p.request == request && p.status != nil {
		p.status(true, nil)
	}
}

// HandleKey accepts navigation forwarded from a sibling focus target.
func (p *Picker[T]) HandleKey(key input.Key) bool {
	if !key.Down() {
		return false
	}
	if p.filter.Handle(key) {
		return true
	}
	if key.Is(input.Esc, 0) && p.cancel != nil {
		if key.Transition == input.Press {
			p.cancel()
		}
		return true
	}
	return false
}
