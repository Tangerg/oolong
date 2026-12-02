package base

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// choiceList is what Select and MultiSelect share: a labelled list of options
// under one identity rule, with its keys, row limit and row painter. Each field
// adds only what its answer is and how a row shows it.
type choiceList[T any] struct {
	field
	label string
	// rowLimit caps how many options are shown at once. Zero shows them all.
	rowLimit int
	// keys say which keystrokes move the cursor and, for a MultiSelect, take.
	// Nil reads through the field's defaults.
	keys keyBinding
	// rowPainter optionally draws a one-row choice. Nil uses Look's default
	// choice row. Like Draw, it must be pure.
	rowPainter   ChoiceRow[T]
	list         rows[Option[T]]
	matcher      keymap.Matcher
	sameIdentity func(T, T) bool
	revision     uint64
}

// ChoiceRow draws one option of a Select or MultiSelect. Under marks the cursor's
// row and taken whether the option is part of the answer; a MultiSelect reports
// them independently, so either may hold without the other.
type ChoiceRow[T any] func(view grid.View, option Option[T], under, taken bool, look Look)

func (c *choiceList[T]) initialize(label string, same func(T, T) bool, rows int, keys *keymap.Map, row ChoiceRow[T]) {
	c.label, c.sameIdentity, c.rowLimit = strings.Clone(label), same, rows
	c.keys, c.rowPainter = keyBinding{current: keys}, row
}

// adopt makes element the identity of the field and of the list it draws with.
func (c *choiceList[T]) adopt(element scene.Element) {
	c.element = element
	c.list.adopt(element)
	c.keys.attach(element, &c.matcher)
}

func (c *choiceList[T]) Label() string { return c.label }

func (c *choiceList[T]) SetLabel(value string) {
	setting.Assign(c.element, &c.label, strings.Clone(value))
}

// Options returns a copy of what is on offer.
func (c *choiceList[T]) Options() []Option[T] { return slices.Clone(c.list.items) }

func (c *choiceList[T]) Rows() int { return c.rowLimit }

// SetRows panics for a negative limit. Zero permits all options to contribute to height.
func (c *choiceList[T]) SetRows(value int) {
	requireMutable(c.element)
	requireNonNegative("choice Rows", value)
	if c.rowLimit == value {
		return
	}
	c.rowLimit = value
	c.element.Invalidate()
}

func (c *choiceList[T]) Row() ChoiceRow[T] { return c.rowPainter }

func (c *choiceList[T]) SetRow(value ChoiceRow[T]) {
	setting.Replace(c.element, &c.rowPainter, value)
}

func (c *choiceList[T]) Keys() *keymap.Map { return c.keys.current }

func (c *choiceList[T]) SetKeys(keys *keymap.Map) {
	c.keys.set(c.element, &c.matcher, keys)
}

// requireReplacement admits options before any identity read, so a refused
// replacement leaves the field whole.
func (c *choiceList[T]) requireReplacement(options []Option[T]) {
	requireMutable(c.element)
	if len(options) > 0 && c.sameIdentity == nil {
		panic("base: choice options require Same in the construction config")
	}
	c.list.requireReplacement()
}

// replace installs options with the cursor at, lets install put the answer that
// follows them in place, and commits both with the answer revision as one
// transition, so its notification observes them together.
func (c *choiceList[T]) replace(options []Option[T], at int, revision uint64, install func()) {
	c.matcher.Reset(func() {
		c.list.replaceItems(options, at)
		for i := range c.list.items {
			c.list.items[i].Label = strings.Clone(c.list.items[i].Label)
		}
		if install != nil {
			install()
		}
		c.revision = revision
		c.invalidateValidation()
		c.list.notifyChange()
	})
}

func (c *choiceList[T]) HeightForWidth(int) int {
	rows := len(c.list.items)
	if c.rowLimit > 0 {
		rows = min(rows, c.rowLimit)
	}
	return layout.Sum(max(rows, 1), c.rows(c.label, nil))
}

// drawRows paints the visible options; taken reports whether an option is part
// of the answer.
func (c *choiceList[T]) drawRows(v scene.Frame, look Look, taken func(option Option[T], under bool) bool) {
	c.list.DrawRows(c.frame(v, c.label, look, nil), func(v grid.View, _ int, option Option[T], under bool) {
		chosen := taken(option, under)
		if c.rowPainter != nil {
			c.rowPainter(v, option, under, chosen, look)
		} else {
			look.choice(v, option.Label, under, chosen)
		}
	})
}

func (c *choiceList[T]) focusChanged(has bool, validate func() error) {
	change := func() {
		c.focus(has, c.list.focusChanged, validate)
	}
	if has {
		change()
	} else {
		c.matcher.Reset(change)
	}
}

// Revision identifies the answer snapshot. A different answer or a replacement
// collection with an available answer advances it conservatively; Same cannot
// establish equality of arbitrary payloads.
func (c *choiceList[T]) Revision() uint64 { return c.revision }
