package base

import (
	"context"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// MultiSelect asks for any number of its options and keeps them independently of its
// cursor. [Toggle] or a click takes the option on a row, or gives it back.
// Construct it with [NewMultiSelect]. A MultiSelect must not be copied after first use.
type MultiSelect[T comparable] struct {
	choices[T]
	// taken lists the options in the answer by their place, ascending.
	taken []int
	// answer identifies the set taken, whatever becomes of the cursor.
	answer uint64
	limit  int
}

type MultiSelectConfig[T comparable] struct {
	OptionsConfig[T]
	// Initial holds the values taken to start with. Values not on offer are ignored.
	Initial []T
	// Limit is how many options may be taken at once; zero allows every one.
	// It applies before Initial, which must respect it.
	Limit int
}

// NewMultiSelect panics for a negative MaxRows or Limit, an unknown Axis, an Initial
// set larger than Limit, or two options that share a value.
func NewMultiSelect[T comparable](config MultiSelectConfig[T]) *MultiSelect[T] {
	requireNonNegative("multi-select Limit", config.Limit)
	m := &MultiSelect[T]{limit: config.Limit}
	m.configure(config.OptionsConfig, rowsPolicy[Option[T]]{
		describe: func(at int, row Row[Option[T]]) Row[Option[T]] {
			_, row.Taken = slices.BinarySearch(m.taken, at)
			return row
		},
		handle: func(row int, action keymap.Action) bool {
			if action == Toggle {
				m.toggle(row)
			}
			return action == Toggle
		},
		click: Toggle,
	})
	m.present(config.OptionsConfig, multiSelectKeys, func() scene.Semantic {
		return scene.Semantic{Role: scene.RoleList, Value: m.takenLabels()}
	}, m.selectAction(), m.setTakenAction())
	m.SetItems(config.Items)
	taken := m.places(config.Initial)
	if !m.admits(len(taken)) {
		panic("base: multi-select Initial exceeds its Limit")
	}
	m.store(taken)
	return m
}

// SetItems replaces the options. Every option taken stays taken wherever it moved, as
// the cursor stays on its own, and one that is gone is no longer taken. The slice is
// copied. SetItems panics, leaving the control as it was, for two options that share a
// value.
func (m *MultiSelect[T]) SetItems(options []Option[T]) {
	requireMutable(m.element)
	places := optionPlaces(options)
	taken := make([]int, 0, len(m.taken))
	for _, value := range m.Taken() {
		if at, offered := places[value]; offered {
			taken = append(taken, at)
		}
	}
	slices.Sort(taken)
	cursor := m.cursor
	if current, ok := m.Current(); ok {
		if at, offered := places[current.Value]; offered {
			cursor = at
		}
	}
	m.publish(func() ([]int, int) {
		if len(taken) != len(m.taken) {
			m.answer++
		}
		m.adopt(options)
		m.taken = taken
		return nil, cursor
	})
}

// Revision identifies the set taken. Moving the cursor leaves it unchanged.
func (m *MultiSelect[T]) Revision() uint64 { return m.answer }

// SetLimit changes how many options may be taken at once. Zero allows every one.
// Lowering the limit keeps the earliest in option order. SetLimit panics for a negative
// limit.
func (m *MultiSelect[T]) SetLimit(limit int) {
	requireMutable(m.element)
	requireNonNegative("multi-select Limit", limit)
	if m.limit == limit {
		return
	}
	m.limit = limit
	if !m.admits(len(m.taken)) {
		m.store(m.taken[:limit])
		return
	}
	m.element.Invalidate()
}

// admits is the one choice-limit rule. Interactive paths refuse a count it does not
// admit; programmatic replacement keeps the earliest choices it does.
func (m *MultiSelect[T]) admits(count int) bool { return m.limit == 0 || count <= m.limit }

// Limit reports how many options may be taken at once. Zero allows every one.
func (m *MultiSelect[T]) Limit() int { return m.limit }

// Taken returns the values taken, in option order.
func (m *MultiSelect[T]) Taken() []T {
	if len(m.taken) == 0 {
		return nil
	}
	out := make([]T, len(m.taken))
	for i, at := range m.taken {
		out[i] = m.items[at].Value
	}
	return out
}

func (m *MultiSelect[T]) takenLabels() string {
	labels := make([]string, len(m.taken))
	for i, at := range m.taken {
		labels[i] = m.items[at].Label
	}
	return strings.Join(labels, ", ")
}

// places finds the options with the given values, each once and in option order.
func (m *MultiSelect[T]) places(values []T) []int {
	var places []int
	for _, value := range values {
		if at, offered := m.find(value); offered {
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
	return m.toggle(m.Selected())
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
	m.answered()
	return true
}

// SetTaken takes the options with the given values and no others. Values not on offer
// are ignored, and beyond the limit the earliest options are kept, as when the limit is
// lowered.
func (m *MultiSelect[T]) SetTaken(values []T) {
	requireMutable(m.element)
	taken := m.places(values)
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
	m.answered()
}

func (m *MultiSelect[T]) answered() {
	m.answer++
	m.notifyChange()
}

func (m *MultiSelect[T]) setTakenAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[[]T, []T]{
		ID: scene.ActionSetValue, Label: "Set chosen values",
		Availability: func(values []T) scene.Availability {
			switch {
			case !m.offersAll(values):
				return scene.Unavailable(unavailableValue)
			case !m.admits(len(m.places(values))):
				return scene.Unavailable("selection exceeds the choice limit")
			default:
				return scene.Availability{}
			}
		},
		Run: func(_ context.Context, values []T) (scene.ActionResult[[]T], error) {
			before := m.answer
			m.SetTaken(values)
			return scene.ActionResult[[]T]{State: scene.AppliedIf(m.answer != before), Value: m.Taken()}, nil
		},
	}).Binding()
}

func (m *MultiSelect[T]) offersAll(values []T) bool {
	return !slices.ContainsFunc(values, func(value T) bool { return !m.offers(value) })
}
