package base

import (
	"context"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Option values may contain references; copying an option does not copy its domain data.
// Keep that data immutable while installed and publish replacements with SetOptions
// so validation and submission receipts describe the complete answer.
type Option[T any] struct {
	Label string
	Value T
}

// Equal can supply Same when Go equality defines the choice's identity.
func Equal[T comparable](a, b T) bool { return a == b }

func Options[T ~string](values ...T) []Option[T] {
	out := make([]Option[T], len(values))
	for i, v := range values {
		out[i] = Option[T]{Label: string(v), Value: v}
	}
	return out
}

// Select keeps one choice under the cursor. Moving the cursor selects immediately.
// Construct it with [NewSelect], whose Initial selects an available option;
// [Select.Choose] changes it later. A Select must not be copied after first use.
type Select[T any] struct {
	choiceList[T]
	check func(T) error
}

// SelectConfig fixes identity matching for the field's lifetime. Validation and
// row callbacks have distinct roles: checks may request changes, rows must be pure.
type SelectConfig[T any] struct {
	Key     string
	Initial T
	Options []Option[T]
	Label   string
	// Same is required for non-empty options and must remain a pure, stable
	// identity relation. It does not compare the complete payload for validation.
	Same  func(T, T) bool
	Check func(T) error
	Rows  int
	// Keys of nil uses [DefaultListKeys].
	Keys *keymap.Map
	Row  ChoiceRow[T]
}

// NewSelect panics for negative Rows or non-empty Options without Same.
// An unavailable Initial leaves the first available option selected.
func NewSelect[T any](config SelectConfig[T]) *Select[T] {
	requireNonNegative("choice Rows", config.Rows)
	s := &Select[T]{
		check: config.Check,
		label: strings.Clone(config.Label), sameIdentity: config.Same, rowLimit: config.Rows, rowPainter: config.Row,
	}
	element := scene.NewElement(scene.ElementConfig{
		Key: config.Key, Measure: layout.MeasureRows(s.HeightForWidth), Paint: s.Draw,
		Handle: s.handleEvent, Focusable: always, FocusChanged: s.focusChanged,
		Content: s.list.contentVersion,
		Semantics: func() scene.Semantic {
			choice, _ := s.Chosen()
			return withFeedback(scene.Semantic{Role: scene.RoleList, Name: s.label, Value: choice.Label}, s.Error())
		}, Actions: []scene.ActionBinding{s.selectAction(), collectionReadAction(&s.list, unchangedItem[Option[T]])},
	})
	s.present(element, config.Keys, listKeys, s.Do)
	s.SetOptions(config.Options)
	s.Choose(config.Initial)
	return s
}

func (s *Select[T]) selectAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[T, T]{ID: scene.ActionSelect, Label: "Select", Availability: func(value T) scene.Availability {
		if _, ok := s.indexOf(s.list.items, value); !ok {
			return scene.Unavailable(unavailableValue)
		}
		return scene.Availability{}
	}, Run: func(_ context.Context, value T) (scene.ActionResult[T], error) {
		before := s.selected()
		s.Choose(value)
		state := scene.AppliedIf(before != s.selected())
		selected, _ := s.Chosen()
		return scene.ActionResult[T]{State: state, Value: selected.Value}, nil
	}}).Binding()
}

// SetOptions replaces what is on offer. Select owns the slice. If the selected
// choice still exists under Same, the cursor follows it to its new position.
// Otherwise the cursor is clamped. Non-empty options panic without Same.
// Replacing an available answer advances Revision even when its identity is retained:
// identity does not establish that the complete payload is unchanged.
// Required reads and identity comparisons finish before options or selection change.
// An abnormal exit during preparation preserves the previous field.
func (s *Select[T]) SetOptions(options []Option[T]) {
	s.requireReplacement(options)
	previous, exists := s.Chosen()
	at := s.list.Selected()
	if exists && len(options) != 0 {
		if found, retained := s.indexOf(options, previous.Value); retained {
			at = found
		}
	}
	revision := s.revision
	if exists || len(options) != 0 {
		revision++
	}
	s.replace(options, at, revision, nil)
}

func (s *Select[T]) Chosen() (Option[T], bool) {
	return s.list.At(s.selected())
}

func (s *Select[T]) selected() int { return s.list.Selected() }

func (s *Select[T]) Draw(v scene.Frame) {
	s.DrawWith(v, Look{})
}

func (s *Select[T]) DrawWith(v scene.Frame, look Look) {
	s.drawRows(v, look, func(_ Option[T], under bool) bool { return under })
}

func optionIndex[T any](options []Option[T], value T, sameIdentity func(T, T) bool) int {
	return slices.IndexFunc(options, func(option Option[T]) bool { return sameIdentity(option.Value, value) })
}

func (s *Select[T]) indexOf(options []Option[T], value T) (int, bool) {
	at := readProjection(s.element, func() int { return optionIndex(options, value, s.sameIdentity) })
	return at, at >= 0
}

func (s *Select[T]) handleEvent(event scene.Event) scene.EventResult {
	if mouse, ok := event.Input().(input.Mouse); ok {
		return event.Result(s.list.mouse(event, s.local(event, mouse), s.selectAt))
	}
	return s.list.keys.answer(event)
}

func (s *Select[T]) Do(action keymap.Action) bool {
	return s.list.navigate(action, s.selectAt)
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

func (s *Select[T]) focusChanged(has bool) { s.choiceList.focusChanged(has, s.Validate) }

// Choose selects an available value using the configured identity rule.
func (s *Select[T]) Choose(value T) bool {
	at, ok := s.indexOf(s.list.items, value)
	if !ok {
		return false
	}
	s.selectAt(at)
	return true
}

func (s *Select[T]) selectAt(at int) {
	requireMutable(s.element)
	if s.list.clampIndex(at) != s.list.selected {
		s.revision++
	}
	s.list.Select(at)
}
