package kit

import (
	"context"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// PickerConfig describes a [base.Picker] with a search field above its list and an optional
// row below.
type PickerConfig[T any] struct {
	Scope       *ThemeScope
	Placeholder string
	// List is drawn with Scope. Its Act gets the item that the user picks.
	List base.ListConfig[T]
	// Source finds the matches for a query, as in [base.PickerConfig]. Nil searches the
	// Text of the items in List.
	Source func(ctx context.Context, query string, deliver func(base.Matches[T]))
	// Footer has one row. It is drawn again after every search, so that it can show the
	// number of matches.
	Footer scene.Element
}

// NewPicker panics like [base.NewList].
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
