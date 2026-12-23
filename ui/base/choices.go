package base

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// Option is something a [Select] or a [MultiSelect] offers. Its value may contain
// references; copying an option does not copy its domain data. Keep that data immutable
// while installed and publish replacements with SetOptions, so validation and submission
// receipts describe the complete answer.
type Option[T any] struct {
	// Key names the option: an answer is given by key, and stays with its option when
	// the options are replaced. Empty uses Label, and no two options may share a name.
	// One with neither is known by its place and cannot be asked for by name.
	Key   string
	Label string
	Value T
}

func (o Option[T]) key() string { return cmp.Or(o.Key, o.Label) }

func (o Option[T]) label() string { return o.Label }

func Options[T ~string](values ...T) []Option[T] {
	out := make([]Option[T], len(values))
	for i, v := range values {
		out[i] = Option[T]{Label: string(v), Value: v}
	}
	return out
}

// choices is what Select and MultiSelect share: a labelled field that shows its options
// as rows. Each adds only what its answer is.
type choices[T any] struct {
	field
	label string
	// rowLimit caps how many options are shown at once. Zero shows them all.
	rowLimit int
	list     rows[Option[T]]
	revision uint64
}

func (c *choices[T]) configure(label string, rows int, paint RowPainter[Option[T]], policy rowsPolicy[Option[T]]) {
	requireNonNegative("choice Rows", rows)
	c.label, c.rowLimit = strings.Clone(label), rows
	policy.paint = paintChoice[T]
	c.list.configure(RowsConfig[Option[T]]{Key: Option[T].key, Text: Option[T].label, Row: paint}, policy)
}

// attach connects the field and its rows to the element that shows both.
func (c *choices[T]) attach(element scene.Element, keys *keymap.Map, defaults func() *keymap.Map) {
	c.element = element
	c.list.attach(element, keys, defaults, c.list.keyAction)
}

func (c *choices[T]) Element() scene.Element { return c.element }

// Bindings reads the field's default keys until a map is set.
func (c *choices[T]) Bindings() *Bindings { return c.list.keys }

func (c *choices[T]) Do(action keymap.Action) bool { return c.list.Do(action) }

func (c *choices[T]) Label() string { return c.label }

func (c *choices[T]) SetLabel(value string) {
	setting.AssignText(c.element, &c.label, value)
}

// Options returns a copy of what is on offer.
func (c *choices[T]) Options() []Option[T] { return c.list.Items() }

func (c *choices[T]) Rows() int { return c.rowLimit }

// SetRows panics for a negative limit. Zero permits all options to contribute to height.
func (c *choices[T]) SetRows(value int) {
	requireNonNegative("choice Rows", value)
	setting.Assign(c.element, &c.rowLimit, value)
}

// Row is the configured painter, or nil while the field draws its own rows.
func (c *choices[T]) Row() RowPainter[Option[T]] { return c.list.Row() }

func (c *choices[T]) SetRow(value RowPainter[Option[T]]) { c.list.SetRow(value) }

// Revision identifies the answer snapshot. A different answer or a replacement
// collection with an available answer advances it conservatively: a key names an
// option, and cannot establish that its value is unchanged.
func (c *choices[T]) Revision() uint64 { return c.revision }

// replace installs options with the cursor still on its own. answer puts the answer that
// goes with them in place and reports whether there was one to replace; it and the
// options are one transition, so an observer sees them together.
func (c *choices[T]) replace(options []Option[T], answer func(successor func(at int) int) (replaced bool)) {
	requireMutable(c.element)
	successor := c.list.successors(options)
	cursor := -1
	if c.list.Shown() != 0 {
		cursor = successor(c.list.cursor)
	}
	if cursor < 0 {
		cursor = c.list.cursor
	}
	c.list.publish(func() ([]int, int) {
		if answer(successor) {
			c.revision++
		}
		c.list.items = own(c.list.items, options)
		for i := range c.list.items {
			option := &c.list.items[i]
			option.Key, option.Label = strings.Clone(option.Key), strings.Clone(option.Label)
		}
		c.invalidateValidation()
		return nil, cursor
	})
}

// find is the place of the option with a key.
func (c *choices[T]) find(key string) (int, bool) {
	at := slices.IndexFunc(c.list.items, func(option Option[T]) bool { return option.key() == key })
	return at, at >= 0 && key != ""
}

func (c *choices[T]) HeightForWidth(int) int {
	rows := c.list.Shown()
	if c.rowLimit > 0 {
		rows = min(rows, c.rowLimit)
	}
	return layout.Sum(max(rows, 1), c.rows(c.label, nil))
}

func (c *choices[T]) Draw(frame scene.Frame) { c.DrawWith(frame, Look{}) }

// DrawWith paints the field using this frame's look without changing configuration.
// It panics unless the field is mounted in the frame's scene outside read-only projection.
func (c *choices[T]) DrawWith(frame scene.Frame, look Look) {
	c.list.draw(c.frame(frame, c.label, look, nil), look, c.list.painter)
}

func (c *choices[T]) handleEvent(event scene.Event) scene.EventResult {
	if mouse, ok := event.Input().(input.Mouse); ok {
		return event.Result(c.list.mouse(event, c.local(event, mouse)))
	}
	return c.list.keys.answer(event)
}

func (c *choices[T]) focusChanged(has bool, validate func() error) {
	if !has {
		c.list.pointer.Left()
	}
	c.list.keys.focusChange(has, func() { c.focus(has, nil, validate) })
}

// paintChoice marks an option that is part of the answer apart from the cursor, because
// a MultiSelect has either without the other.
func paintChoice[T any](view RowView, row Row[Option[T]]) {
	style := view.Band(row.Selected)
	mark, columns := view.Look.choiceMark(row.Taken)
	marked := style
	if row.Taken {
		marked = style.Merge(view.Look.Accent)
	}
	view.label(0, mark, nil, marked)
	view.label(columns, row.Text, row.Match.At, style)
}
