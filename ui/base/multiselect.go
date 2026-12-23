package base

import (
	"context"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// MultiSelect keeps a set of choices independently of its cursor. [Toggle] or a click
// takes the option on a row, or gives it back.
// Construct it with [NewMultiSelect]. A MultiSelect must not be copied after first use.
type MultiSelect[T any] struct {
	choices[T]
	// taken lists the options in the answer by their place, ascending.
	taken []int
	limit int
	check func([]T) error
}

type MultiSelectConfig[T any] struct {
	Key string
	// Initial holds the keys of the options taken to start with. Keys not on offer are
	// ignored.
	Initial []string
	Options []Option[T]
	Label   string
	Check   func([]T) error
	// Rows caps how many options are shown at once. Zero shows them all.
	Rows int
	// Limit is how many choices may be taken at once; zero allows every option.
	// It applies before Initial, which must respect it.
	Limit int
	// Keys of nil uses [DefaultMultiSelectKeys].
	Keys *keymap.Map
	// Row draws one option. Nil draws its label with a mark for the answer.
	Row RowPainter[Option[T]]
}

// NewMultiSelect panics for negative Rows or Limit, an Initial set larger than
// Limit, or two options that share a key.
func NewMultiSelect[T any](config MultiSelectConfig[T]) *MultiSelect[T] {
	requireNonNegative("multi-select Limit", config.Limit)
	m := &MultiSelect[T]{check: config.Check, limit: config.Limit}
	m.configure(config.Label, config.Rows, config.Row, rowsPolicy[Option[T]]{
		describe: func(at int, row Row[Option[T]]) Row[Option[T]] {
			_, row.Taken = slices.BinarySearch(m.taken, at)
			return row
		},
		own: func(row int, action keymap.Action) bool {
			if action == Toggle {
				m.toggle(row)
			}
			return action == Toggle
		},
		click: Toggle,
	})
	m.attach(scene.NewElement(scene.ElementConfig{
		Key: config.Key, Measure: layout.MeasureRows(m.HeightForWidth), Paint: m.Draw,
		Handle: m.handleEvent, Focusable: always, FocusChanged: m.focusChanged,
		Content: m.list.contentVersion,
		Semantics: func() scene.Semantic {
			return withFeedback(scene.Semantic{Role: scene.RoleList, Name: m.label, Value: m.takenLabels()}, m.Error())
		}, Actions: []scene.ActionBinding{m.list.readAction(), m.list.selectAction(), m.setTakenAction()},
	}), config.Keys, multiSelectKeys)
	m.SetOptions(config.Options)
	taken := m.places(config.Initial)
	if !m.admits(len(taken)) {
		panic("base: multi-select Initial exceeds its Limit")
	}
	m.store(taken)
	return m
}

// SetOptions replaces what is on offer. Every option taken stays taken wherever it
// moved, as the cursor stays on its own. The slice is copied. The replacement supplies
// the complete values, so a non-empty prior answer advances Revision even when every
// option in it remains. SetOptions panics, leaving the field as it was, for two options
// that share a key.
func (m *MultiSelect[T]) SetOptions(options []Option[T]) {
	m.replace(options, func(successor func(int) int) bool {
		answered := len(m.taken) != 0
		taken := make([]int, 0, len(m.taken))
		for _, at := range m.taken {
			if next := successor(at); next >= 0 {
				taken = append(taken, next)
			}
		}
		slices.Sort(taken)
		m.taken = taken
		return answered
	})
}

// SetLimit changes how many choices may be taken at once. Zero allows every option.
// Lowering the limit keeps the earliest choices in option order. SetLimit panics for
// a negative limit.
func (m *MultiSelect[T]) SetLimit(limit int) {
	requireMutable(m.element)
	requireNonNegative("multi-select Limit", limit)
	if m.limit == limit {
		return
	}
	m.limit = limit
	m.invalidateValidation()
	if !m.admits(len(m.taken)) {
		m.store(m.taken[:limit])
		return
	}
	m.element.Invalidate()
}

// admits is the one choice-limit rule. Interactive paths refuse a count it does not
// admit; programmatic replacement keeps the earliest choices it does.
func (m *MultiSelect[T]) admits(count int) bool { return m.limit == 0 || count <= m.limit }

// Limit reports how many choices may be taken at once. Zero allows every option.
func (m *MultiSelect[T]) Limit() int { return m.limit }

// Taken returns the values taken, in option order.
func (m *MultiSelect[T]) Taken() []T {
	if len(m.taken) == 0 {
		return nil
	}
	out := make([]T, len(m.taken))
	for i, at := range m.taken {
		out[i] = m.list.items[at].Value
	}
	return out
}

// takenKeys are the keys of the options taken, in option order.
func (m *MultiSelect[T]) takenKeys() []string {
	keys := make([]string, len(m.taken))
	for i, at := range m.taken {
		keys[i] = m.list.items[at].key()
	}
	return keys
}

func (m *MultiSelect[T]) takenLabels() string {
	labels := make([]string, len(m.taken))
	for i, at := range m.taken {
		labels[i] = m.list.items[at].Label
	}
	return strings.Join(labels, ", ")
}

// places finds the options with the given keys, each once and in option order.
func (m *MultiSelect[T]) places(keys []string) []int {
	var places []int
	for _, key := range keys {
		if at, ok := m.find(key); ok {
			places = append(places, at)
		}
	}
	slices.Sort(places)
	return slices.Compact(places)
}

// Toggle takes the option under the cursor, or gives it back, and reports whether
// anything changed. Nothing changes when the limit is reached.
func (m *MultiSelect[T]) Toggle() bool {
	requireMutable(m.element)
	return m.toggle(m.list.Selected())
}

func (m *MultiSelect[T]) toggle(at int) bool {
	place, taken := slices.BinarySearch(m.taken, at)
	switch {
	case at < 0:
		return false
	case taken:
		m.taken = slices.Delete(m.taken, place, place+1)
	case !m.admits(len(m.taken) + 1):
		return false
	default:
		m.taken = slices.Insert(m.taken, place, at)
	}
	m.answerChanged()
	return true
}

func (m *MultiSelect[T]) Validate() error { return m.validate(nil, m.Revision, m.checkAnswer) }

// SetCheck revokes old results because validation belongs to the rule as well as
// the answer. Reinstalling the same callback also revokes receipts; nil removes it.
func (m *MultiSelect[T]) SetCheck(check func([]T) error) {
	requireMutable(m.element)
	m.check = check
	m.InvalidateValidation()
}

func (m *MultiSelect[T]) checkAnswer() error {
	if m.check == nil {
		return nil
	}
	return m.check(m.Taken())
}

func (m *MultiSelect[T]) focusChanged(has bool) { m.choices.focusChanged(has, m.Validate) }

// SetTaken takes the options with the given keys and no others. Keys not on offer are
// ignored, and beyond the limit the earliest choices in option order are kept, as when
// the limit is lowered.
func (m *MultiSelect[T]) SetTaken(keys []string) {
	requireMutable(m.element)
	taken := m.places(keys)
	if !m.admits(len(taken)) {
		taken = taken[:m.limit]
	}
	m.store(taken)
}

func (m *MultiSelect[T]) store(taken []int) {
	if slices.Equal(m.taken, taken) {
		return
	}
	m.taken = taken
	m.answerChanged()
}

func (m *MultiSelect[T]) answerChanged() {
	m.revision++
	m.element.Invalidate()
}

func (m *MultiSelect[T]) setTakenAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[[]string, []string]{
		ID: scene.ActionSetValue, Label: "Set chosen values",
		Availability: func(keys []string) scene.Availability {
			for _, key := range keys {
				if _, ok := m.find(key); !ok {
					return scene.Unavailable(unavailableValue)
				}
			}
			if !m.admits(len(m.places(keys))) {
				return scene.Unavailable("selection exceeds the choice limit")
			}
			return scene.Availability{}
		},
		Run: func(_ context.Context, keys []string) (scene.ActionResult[[]string], error) {
			before := m.revision
			m.SetTaken(keys)
			return scene.ActionResult[[]string]{State: scene.AppliedIf(m.revision != before), Value: m.takenKeys()}, nil
		},
	}).Binding()
}
