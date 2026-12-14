package kit

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// PickerConfig combines a one-line search field, ranked choices and an optional
// single-row footer. QueryChanged replaces local matching for external sources.
type PickerConfig[T any] struct {
	Scope        *ThemeScope
	Glyphs       Glyphs
	Placeholder  string
	Filter       base.FilterConfig[T]
	Text         func(T) string
	QueryChanged func(string)
	Cancel       func()
	Footer       scene.Element
}

// Picker keeps editing focus on the query while routing navigation and
// activation to the matches. Its source and selection live in Filter.
type Picker[T any] struct {
	query  *base.Editor
	filter *base.Filter[T]
	text   func(T) string
	cancel func()
	group  *scene.Group
}

func NewPicker[T any](cfg PickerConfig[T]) *Picker[T] {
	editor := NewEditor(EditorConfig{
		Behavior: base.EditorConfig{SingleLine: true, Placeholder: cfg.Placeholder},
		Scope:    cfg.Scope, Glyphs: cfg.Glyphs, Prompt: cfg.Glyphs.Marker + " ",
	})
	p := &Picker[T]{query: editor.Controller(), filter: base.NewFilter(cfg.Filter), text: cfg.Text, cancel: cfg.Cancel}
	changed := cfg.QueryChanged
	if changed == nil {
		changed = p.filter.SetPattern
	}
	p.query.Session().Subscribe(func(base.ChangeMap) { changed(p.query.Text()) })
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
	p.query.Session().Reset("")
	p.filter.Select(0)
}

// HandleKey accepts navigation forwarded from a sibling focus target.
func (p *Picker[T]) HandleKey(key input.Key) bool {
	if !key.Down() {
		return false
	}
	switch key.Code {
	case input.Enter:
		p.filter.Do(base.Activate)
		return true
	case input.Esc:
		if p.cancel == nil {
			return false
		}
		p.cancel()
		return true
	case input.Up, input.Down, input.PageUp, input.PageDown, input.Home, input.End:
		return p.filter.Handle(key)
	default:
		return false
	}
}
