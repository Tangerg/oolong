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

// Option is one choice of a [Select] or a [MultiSelect]. Its value identifies it, so no
// two options may share one.
type Option[T comparable] struct {
	Label string
	Value T
}

func (o Option[T]) label() string { return o.Label }

func (o Option[T]) key() (T, bool) { return o.Value, true }

// Options returns options whose labels are their values.
func Options[T ~string](values ...T) []Option[T] {
	out := make([]Option[T], len(values))
	for i, v := range values {
		out[i] = Option[T]{Label: string(v), Value: v}
	}
	return out
}

// YesNo returns the options true and false under the given labels. [layout.Across] shows
// them side by side.
func YesNo(yes, no string) []Option[bool] {
	return []Option[bool]{{Label: yes, Value: true}, {Label: no, Value: false}}
}

// OptionsConfig describes the options of a [Select] or a [MultiSelect].
type OptionsConfig[T comparable] struct {
	Key string
	// Items are copied. Two with the same value panic.
	Items []Option[T]
	// Axis is [layout.Down] for one option per line, or [layout.Across] for options that
	// follow one another and wrap.
	Axis layout.Axis
	// MaxRows limits the height the control asks for. Zero means no limit.
	MaxRows int
	// Wrap moves the cursor from either end to the other.
	Wrap bool
	// Keys may be nil, which uses the defaults for Axis.
	Keys *keymap.Map
	// Look may be nil, which uses the zero [Look].
	Look LookSource
	// Row draws one option. Nil draws a mark and the label.
	Row RowPainter[Option[T]]
}

type choices[T comparable] struct{ rows[Option[T], T] }

func (c *choices[T]) configure(config OptionsConfig[T], policy rowsPolicy[Option[T], T]) {
	if err := config.Axis.Validate(); err != nil {
		panic(err)
	}
	policy.paint, policy.key = paintChoice[T], Option[T].key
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

func (c *choices[T]) present(config OptionsConfig[T], defaults func() *keymap.Map, semantics func() scene.Semantic, actions ...scene.ActionBinding) {
	if c.across() {
		defaults = acrossKeys
	}
	c.rows.present(scene.ElementConfig{
		Key: config.Key, Semantics: semantics, Actions: append(actions, c.readAction()),
	}, bindingsConfig{keys: config.Keys, defaults: defaults, do: c.Do})
}

func (c *choices[T]) across() bool { return c.columns != nil }

func (c *choices[T]) find(value T) (int, bool) {
	at := slices.IndexFunc(c.items, func(option Option[T]) bool { return option.Value == value })
	return at, at >= 0
}

func (c *choices[T]) offers(value T) bool {
	_, offered := c.find(value)
	return offered
}

func (c *choices[T]) adopt(options []Option[T]) {
	c.rows.adopt(own(c.items, options))
	for i := range c.items {
		c.items[i].Label = strings.Clone(c.items[i].Label)
	}
}

// optionPlaces panics for options that share a value, because an answer could not tell
// them apart.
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

// paintChoice marks the answer apart from the cursor, because a row of a MultiSelect can
// have one without the other.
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
