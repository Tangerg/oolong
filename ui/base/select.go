package base

import (
	"context"

	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Select asks for one of its options. The cursor is the answer: moving it chooses, and a
// change of the answer from elsewhere moves it. The answer is kept in a [Value]. One of its
// own always stays on an option, if there are any. A shared one, from Owner in
// [SelectConfig], may not be offered, and then nothing is chosen. Create it with
// [NewSelect]. A Select must not be copied after first use.
type Select[T comparable] struct {
	choices[T]
	owner    *Value[T]
	follower *follower
	// own is set if the Select made owner, so that it may change the answer itself.
	own bool
}

type SelectConfig[T comparable] struct {
	OptionsConfig[T]
	// Initial is replaced by the first option if it is not offered.
	Initial T
	// Owner holds an answer that is shared with other code. It excludes Initial.
	Owner *Value[T]
}

// NewSelect panics for a negative MaxRows, an unknown Axis, two options with the same
// value, and an Owner together with Initial.
func NewSelect[T comparable](config SelectConfig[T]) *Select[T] {
	s := &Select[T]{}
	s.owner, s.own = ownedValue(config.Owner, config.Initial)
	s.configure(config.OptionsConfig, rowsPolicy[Option[T], T]{
		describe: func(_ int, row Row[Option[T]]) Row[Option[T]] {
			row.Taken = row.Item.Value == s.Value()
			return row
		},
		handle: s.turn,
		choose: func(row int) {
			if option, ok := s.At(row); ok {
				s.ask(option.Value)
			}
		},
	})
	s.present(config.OptionsConfig, listKeys, func() scene.Semantic {
		chosen, _ := s.Chosen()
		return scene.Semantic{Role: scene.RoleList, Value: chosen.Label}
	}, s.owner.action(s.offers))
	s.follower = s.owner.followers.add(s.element, s.follow, s.notifyChange)
	s.SetItems(config.Items)
	return s
}

func ownedValue[T comparable](owner *Value[T], initial T) (value *Value[T], own bool) {
	if owner == nil {
		return NewValue(ValueConfig[T]{Initial: initial}), true
	}
	var zero T
	if initial != zero {
		panic("base: Initial and Owner are mutually exclusive")
	}
	return owner, false
}

// SetItems replaces the options. If the answer is no longer offered, a Select with a value
// of its own takes the option on the cursor's row. Two options with the same value panic,
// and nothing has changed.
func (s *Select[T]) SetItems(options []Option[T]) {
	requireMutable(s.element)
	at, offered := optionPlaces(options)[s.Value()]
	replaced := s.own && !offered && len(options) != 0
	if !offered {
		at = min(s.cursor, max(len(options)-1, 0))
	}
	if replaced {
		s.owner.followers.requireMutable()
		defer s.owner.announce(s.follower)
	}
	s.publish(func() ([]int, int) {
		s.adopt(options)
		if replaced {
			s.owner.assign(options[at].Value)
		}
		return nil, at
	})
}

func (s *Select[T]) follow() {
	if at, offered := s.find(s.Value()); offered {
		s.moveTo(at)
	}
}

func (s *Select[T]) Owner() *Value[T] { return s.owner }

// Value returns the answer, which may not be offered; see [Select.Chosen].
func (s *Select[T]) Value() T { return s.owner.Get() }

func (s *Select[T]) Revision() uint64 { return s.owner.Revision() }

// Chosen returns the option of the answer, or false if it is not offered.
func (s *Select[T]) Chosen() (Option[T], bool) {
	at, _ := s.find(s.Value())
	return s.At(at)
}

// Choose asks for the option with this value, as moving the cursor does, and reports
// whether it is offered.
func (s *Select[T]) Choose(value T) bool {
	offered := s.offers(value)
	if offered {
		s.ask(value)
	}
	return offered
}

func (s *Select[T]) ask(value T) {
	s.feedback.run(s.element, func() (scene.ActionState, error) {
		return s.owner.Request(context.Background(), value)
	})
}

// turn moves to the next option and wraps, so that one key is enough for yes or no.
func (s *Select[T]) turn(row int, action keymap.Action) bool {
	if action != Toggle || row < 0 {
		return false
	}
	s.Select(moveIndex(row, 1, s.Shown(), true))
	return true
}
