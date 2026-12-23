package base

import (
	"context"

	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Select asks for one of its options. Its cursor is its answer: moving to an option
// chooses it, and an answer that changes elsewhere moves the cursor.
//
// The answer belongs to a [Value]. A Select that made its own starts on one of its
// options, and takes another when the one it has is no longer offered. It only ever asks
// for an answer shared through [SelectConfig.Owner], which may not be on offer. Nothing
// is chosen then.
//
// Construct it with [NewSelect]. A Select must not be copied after first use.
type Select[T comparable] struct {
	choices[T]
	owner    *Value[T]
	follower *follower
	// own says that the Select made its owner, so it may take another option by itself.
	own bool
}

type SelectConfig[T comparable] struct {
	OptionsConfig[T]
	// Initial is the answer to start from. The first option is used when it is not on
	// offer.
	Initial T
	// Owner is where the answer lives when it does not belong to this control alone. It
	// excludes Initial.
	Owner *Value[T]
}

// NewSelect panics for a negative MaxRows, an unknown Axis, two options that share a
// value, or an Owner next to an Initial.
func NewSelect[T comparable](config SelectConfig[T]) *Select[T] {
	s := &Select[T]{}
	s.owner, s.own = ownedValue(config.Owner, config.Initial)
	s.configure(config.OptionsConfig, rowsPolicy[Option[T]]{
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

// ownedValue is the value a control shows: the one it was given, or one of its own.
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

// SetItems replaces the options. The answer keeps its option wherever that moved. When
// it is gone, a Select with an answer of its own takes the option now on the cursor's
// row. The slice is copied. SetItems panics, leaving the control as it was, for two
// options that share a value.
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

// follow moves the cursor to the answer in force, if that is on offer.
func (s *Select[T]) follow() {
	if at, offered := s.find(s.Value()); offered {
		s.moveTo(at)
	}
}

// Owner is where the answer lives.
func (s *Select[T]) Owner() *Value[T] { return s.owner }

// Value is the answer in force. It is not on offer when [Select.Chosen] finds nothing.
func (s *Select[T]) Value() T { return s.owner.Get() }

// Revision identifies the answer in force.
func (s *Select[T]) Revision() uint64 { return s.owner.Revision() }

// Chosen is the option in force, and whether the answer is on offer.
func (s *Select[T]) Chosen() (Option[T], bool) {
	at, _ := s.find(s.Value())
	return s.At(at)
}

// Choose asks for the option with a value, as a reader who moves there does, and
// reports whether it is on offer.
func (s *Select[T]) Choose(value T) bool {
	offered := s.offers(value)
	if offered {
		s.ask(value)
	}
	return offered
}

// ask requests an answer for a reader, who is shown what went wrong.
func (s *Select[T]) ask(value T) {
	s.feedback.run(s.element, func() (scene.ActionState, error) {
		return s.owner.Request(context.Background(), value)
	})
}

// turn goes around the options, so one key can answer a yes or a no.
func (s *Select[T]) turn(row int, action keymap.Action) bool {
	if action != Toggle || row < 0 {
		return false
	}
	s.Select(moveIndex(row, 1, s.Shown(), true))
	return true
}
