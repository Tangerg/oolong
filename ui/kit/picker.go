package kit

import (
	"context"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// PickerConfig describes a one-line search field, the list of what it finds below it
// and an optional row below both.
type PickerConfig[T any] struct {
	Scope       *ThemeScope
	Placeholder string
	// List shows the matches and is dressed with Scope. Its Act takes the one a reader
	// picks.
	List base.ListConfig[T]
	// Source finds the matches for a query, as [base.PickerConfig].Source does. Without
	// one the query is matched against the Text of the list's own items.
	Source func(ctx context.Context, query string, deliver func(base.Matches[T]))
	// Footer has one row. It is drawn again after every search, so it can report how
	// many matches there are or that they are still being looked up.
	Footer scene.Element
}

// NewPicker lays out a [base.Picker]. It panics for a List that [base.NewList] refuses.
func NewPicker[T any](config PickerConfig[T]) *base.Picker[T] {
	query := NewEditor(EditorConfig{
		Behavior: base.EditorConfig{SingleLine: true, Placeholder: config.Placeholder},
		Scope:    config.Scope, Prompt: Glyphs.Prompt,
	})
	list := base.NewList(config.List)
	Dress(list, config.Scope)
	items := []scene.Item{{Element: query.Element(), Size: layout.Fixed(1)}, {Element: list.Element(), Size: layout.Flex(1)}}
	if !config.Footer.IsZero() {
		items = append(items, scene.Item{Element: config.Footer, Size: layout.Fixed(1)})
	}
	return base.NewPicker(base.PickerConfig[T]{
		Query: query.Controller(), List: list, Source: config.Source,
		Content: scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: items}).Element(),
	})
}
