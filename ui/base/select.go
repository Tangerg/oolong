package base

import (
	"context"

	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Select keeps one choice under the cursor. Moving the cursor selects immediately.
// Construct it with [NewSelect]. A Select must not be copied after first use.
type Select[T any] struct {
	choices[T]
	check func(T) error
}

type SelectConfig[T any] struct {
	Key string
	// Initial is the key of the option to start on. The first one is used for a key
	// that is not on offer.
	Initial string
	Options []Option[T]
	Label   string
	Check   func(T) error
	// Rows caps how many options are shown at once. Zero shows them all.
	Rows int
	// Keys of nil uses [DefaultListKeys].
	Keys *keymap.Map
	// Row draws one option. Nil draws its label with a mark for the answer.
	Row RowPainter[Option[T]]
}

// NewSelect panics for negative Rows or two options that share a key.
func NewSelect[T any](config SelectConfig[T]) *Select[T] {
	s := &Select[T]{check: config.Check}
	s.configure(config.Label, config.Rows, config.Row, rowsPolicy[Option[T]]{
		describe: func(_ int, row Row[Option[T]]) Row[Option[T]] {
			row.Taken = row.Selected
			return row
		},
		moved: func() { s.revision++ },
	})
	s.attach(scene.NewElement(scene.ElementConfig{
		Key: config.Key, Measure: layout.MeasureRows(s.HeightForWidth), Paint: s.Draw,
		Handle: s.handleEvent, Focusable: always, FocusChanged: s.focusChanged,
		Content: s.list.contentVersion,
		Semantics: func() scene.Semantic {
			choice, _ := s.Chosen()
			return withFeedback(scene.Semantic{Role: scene.RoleList, Name: s.label, Value: choice.Label}, s.Error())
		}, Actions: []scene.ActionBinding{s.chooseAction(), s.list.readAction()},
	}), config.Keys, listKeys)
	s.SetOptions(config.Options)
	s.Choose(config.Initial)
	return s
}

func (s *Select[T]) chooseAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[string, Option[T]]{
		ID: scene.ActionSelect, Label: "Select",
		Availability: func(key string) scene.Availability {
			if _, ok := s.find(key); !ok {
				return scene.Unavailable(unavailableValue)
			}
			return scene.Availability{}
		},
		Run: func(_ context.Context, key string) (scene.ActionResult[Option[T]], error) {
			before := s.revision
			s.Choose(key)
			chosen, _ := s.Chosen()
			return scene.ActionResult[Option[T]]{State: scene.AppliedIf(before != s.revision), Value: chosen}, nil
		},
	}).Binding()
}

// SetOptions replaces what is on offer. The cursor stays on the chosen option wherever
// it moved, and on its row when that option is gone. The slice is copied. Replacing an
// available answer advances Revision even when its option remains. SetOptions panics,
// leaving the field as it was, for two options that share a key.
func (s *Select[T]) SetOptions(options []Option[T]) {
	s.replace(options, func(func(int) int) bool { return s.list.Len() != 0 || len(options) != 0 })
}

// Chosen is the option under the cursor, and whether there is one.
func (s *Select[T]) Chosen() (Option[T], bool) { return s.list.Current() }

// Choose selects the option with a key and reports whether there is one.
func (s *Select[T]) Choose(key string) bool {
	at, ok := s.find(key)
	if ok {
		s.list.Select(at)
	}
	return ok
}

func (s *Select[T]) Validate() error {
	return s.validate(nil, s.Revision, s.checkAnswer)
}

// SetCheck revokes old results because validation belongs to the rule as well as
// the answer. Reinstalling the same callback also revokes receipts; nil removes it.
func (s *Select[T]) SetCheck(check func(T) error) {
	requireMutable(s.element)
	s.check = check
	s.InvalidateValidation()
}

func (s *Select[T]) checkAnswer() error {
	if s.check == nil {
		return nil
	}
	chosen, _ := s.Chosen()
	return s.check(chosen.Value)
}

func (s *Select[T]) focusChanged(has bool) { s.choices.focusChanged(has, s.Validate) }
