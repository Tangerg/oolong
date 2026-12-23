package base

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Option is something a [Select] or a [MultiSelect] offers. Its value is what it is
// known by: an answer is a value, it stays when the options are replaced, and no two
// options may share one. The label is only what a reader sees.
type Option[T comparable] struct {
	Label string
	Value T
}

func (o Option[T]) label() string { return o.Label }

// Options offers strings that read as themselves.
func Options[T ~string](values ...T) []Option[T] {
	out := make([]Option[T], len(values))
	for i, v := range values {
		out[i] = Option[T]{Label: string(v), Value: v}
	}
	return out
}

// YesNo offers a yes and a no under those labels. A reader finds the two beside each
// other in a [Select] that runs [layout.Across].
func YesNo(yes, no string) []Option[bool] {
	return []Option[bool]{{Label: yes, Value: true}, {Label: no, Value: false}}
}

// OptionsConfig is what a [Select] and a [MultiSelect] have in common: the options and
// how they are shown.
type OptionsConfig[T comparable] struct {
	Key string
	// Items are copied. Two that share a value panic.
	Items []Option[T]
	// Axis is [layout.Down] for one option to a line, and [layout.Across] for options
	// that follow one another and take another line when they no longer fit.
	Axis layout.Axis
	// MaxRows is how many lines the control asks for at most. Zero asks for every one.
	MaxRows int
	// Wrap moves the cursor across the ends instead of stopping there.
	Wrap bool
	// Keys of nil uses the control's defaults for its axis.
	Keys *keymap.Map
	// Look is what the options are drawn with. Nil draws them with the zero [Look].
	Look LookSource
	// Row draws one option. Nil draws its label with a mark for the answer.
	Row RowPainter[Option[T]]
}

// choices is rows of options, inside a Select and a MultiSelect. Each adds only what
// its answer is.
type choices[T comparable] struct{ rows[Option[T]] }

func (c *choices[T]) configure(config OptionsConfig[T], policy rowsPolicy[Option[T]]) {
	if err := config.Axis.Validate(); err != nil {
		panic(err)
	}
	policy.paint = paintChoice[T]
	if config.Axis == layout.Across {
		policy.columns = func(label string) int {
			_, mark := c.Look().choiceMark(false)
			return layout.Sum(mark, text.Width(label))
		}
	}
	c.rows.configure(RowsConfig[Option[T]]{
		Text: Option[T].label, Row: config.Row, Look: config.Look, MaxRows: config.MaxRows, Wrap: config.Wrap,
	}, policy)
}

// present builds the element of the control, which supplies its semantics, the keys it
// answers when its options stand below one another, and further actions.
func (c *choices[T]) present(config OptionsConfig[T], defaults func() *keymap.Map, semantics func() scene.Semantic, actions ...scene.ActionBinding) {
	if c.across() {
		defaults = acrossKeys
	}
	c.rows.present(scene.ElementConfig{
		Key: config.Key, Semantics: semantics, Actions: append(actions, c.readAction()),
	}, bindingsConfig{keys: config.Keys, defaults: defaults, do: c.Do})
}

func (c *choices[T]) across() bool { return c.columns != nil }

// find is the place of the option with a value.
func (c *choices[T]) find(value T) (int, bool) {
	at := slices.IndexFunc(c.items, func(option Option[T]) bool { return option.Value == value })
	return at, at >= 0
}

func (c *choices[T]) offers(value T) bool {
	_, offered := c.find(value)
	return offered
}

// adopt takes ownership of options a replacement has admitted.
func (c *choices[T]) adopt(options []Option[T]) {
	c.items = own(c.items, options)
	for i := range c.items {
		c.items[i].Label = strings.Clone(c.items[i].Label)
	}
}

// optionPlaces finds every option by its value. An answer could not say which of two
// it means, so options that share one are refused before anything changes.
func optionPlaces[T comparable](options []Option[T]) map[T]int {
	places := make(map[T]int, len(options))
	for at, option := range options {
		if _, taken := places[option.Value]; taken {
			panic(fmt.Sprintf("base: two options have the value %v", option.Value))
		}
		places[option.Value] = at
	}
	return places
}

// paintChoice marks an option that is part of the answer apart from the cursor, because
// a MultiSelect has either without the other.
func paintChoice[T comparable](view RowView, row Row[Option[T]]) {
	style := view.Band(row.Selected)
	mark, columns := view.Look.choiceMark(row.Taken)
	marked := style
	if row.Taken {
		marked = style.Merge(view.Look.Accent)
	}
	view.label(0, mark, nil, marked)
	view.label(columns, row.Text, row.Match.At, style)
}
