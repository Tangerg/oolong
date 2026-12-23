package base

import (
	"context"
	"errors"
	"strconv"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Settings uses list navigation and dispatches left, right and activation to the
// current item's change handler. The caller owns and stores the resulting value.
// Construct it with [NewSettings]. A Settings value must not be copied after first use.
type Settings[T any] struct {
	rows[T]

	// Value reports input acceptance; State reports the domain owner's outcome.
	// Acceptance alone cannot tell semantic callers whether a value changed.
	changeValue func(context.Context, int, T, keymap.Action) (scene.ActionResult[bool], error)
	feedback    requestFeedback
}

// SettingsConfig is the complete construction state of [Settings].
type SettingsConfig[T any] struct {
	// Items are copied; item payloads keep their domain ownership.
	Items []T
	// Accepted effects and failures are independent; Applied or Started survives
	// an accompanying error. Value alone only reports input consumption.
	Change func(context.Context, int, T, keymap.Action) (scene.ActionResult[bool], error)
	// Keys binds navigation and value actions. Nil uses [DefaultSettingsKeys].
	Keys *keymap.Map
	Wrap bool
}

func NewSettings[T any](config SettingsConfig[T]) *Settings[T] {
	s := &Settings[T]{changeValue: config.Change}
	element := scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(s.HeightForWidth), Paint: s.Draw,
		Handle: s.handleEvent, Focusable: always, FocusChanged: s.focusChanged,
		Content: s.contentVersion,
		Semantics: func() scene.Semantic {
			return withFeedback(scene.Semantic{Role: scene.RoleList, Value: strconv.Itoa(s.Selected())}, s.ChangeError())
		}, Actions: append(collectionActions(&s.rows, unchangedItem[T]), s.valueActions()...),
	})
	s.configure(element, ListConfig[T]{Wrap: config.Wrap})
	s.bind(config.Keys, settingsKeys, s.Do)
	s.SetItems(config.Items)
	return s
}

func (s *Settings[T]) Do(action keymap.Action) bool {
	requireMutable(s.element)
	if s.rows.Do(action) {
		return true
	}
	if s.changeValue == nil || s.Selected() < 0 {
		return false
	}
	result, _ := s.request(context.Background(), s.Selected(), action, true)
	return result.Value
}

// Request addresses the current item order. It returns the domain's accepted
// effects and error without replacing physical-input feedback. For an observed
// revision-qualified address, use the element's semantic collection actions.
// It panics during presentation or observation.
func (s *Settings[T]) Request(ctx context.Context, index int, action keymap.Action) (scene.ActionResult[bool], error) {
	return s.request(ctx, index, action, false)
}

func (s *Settings[T]) request(ctx context.Context, index int, action keymap.Action, recordError bool) (scene.ActionResult[bool], error) {
	requireMutable(s.element)
	var turn *byte
	if recordError {
		turn = s.feedback.begin()
	}
	result, err := s.applyRequest(ctx, index, action)
	changed := result.State != scene.Unchanged
	if recordError {
		changed = s.feedback.finish(turn, err) || changed
	}
	if changed {
		s.element.Invalidate()
	}
	return result, err
}

func (s *Settings[T]) applyRequest(ctx context.Context, index int, action keymap.Action) (scene.ActionResult[bool], error) {
	if err := ctx.Err(); err != nil {
		return scene.ActionResult[bool]{}, context.Cause(ctx)
	}
	item, ok := s.At(index)
	if !ok || s.changeValue == nil {
		return scene.ActionResult[bool]{}, scene.ErrUnavailable
	}
	result, err := s.changeValue(ctx, index, item, action)
	if stateErr := result.State.Validate(); stateErr != nil {
		return scene.ActionResult[bool]{}, errors.Join(err, stateErr)
	}
	return result, err
}

// ChangeError belongs to the latest physical value request. Request and semantic
// actions return errors to their callers without changing this feedback.
func (s *Settings[T]) ChangeError() error { return s.feedback.err }

func (s *Settings[T]) HeightForWidth(width int) int {
	return layout.Sum(s.rows.HeightForWidth(width), feedbackRows(s.ChangeError()))
}

func (s *Settings[T]) Draw(frame scene.Frame) {
	s.DrawRows(frame, Look{}, s.rowPainter)
}

// DrawRows reserves the same feedback row as Draw before staging list geometry.
// It panics unless the settings owner is mounted in the frame's scene outside
// read-only projection. The painter must be observationally pure.
func (s *Settings[T]) DrawRows(frame scene.Frame, look Look, draw func(grid.View, int, T, bool)) {
	requireProjection(s.element, frame)
	s.rows.DrawRows(feedbackFrame(frame, s.ChangeError(), look), draw)
}

func (s *Settings[T]) valueActions() []scene.ActionBinding {
	return []scene.ActionBinding{
		s.valueAction(scene.ActionIncrement, "Increase value", Increase),
		s.valueAction(scene.ActionDecrement, "Decrease value", Decrease),
		s.valueAction(scene.ActionActivate, "Activate value", Activate),
	}
}

func (s *Settings[T]) valueAction(id scene.ActionID, label string, action keymap.Action) scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[CollectionIndex, bool]{
		ID: id, Label: label,
		Availability: func(address CollectionIndex) scene.Availability {
			if availability := s.indexAvailability(address); availability.Disabled() {
				return availability
			}
			if s.changeValue == nil {
				return scene.Unavailable("setting is read-only")
			}
			return scene.Availability{}
		},
		Run: func(ctx context.Context, address CollectionIndex) (scene.ActionResult[bool], error) {
			return s.Request(ctx, address.Index, action)
		},
	}).Binding()
}

func (s *Settings[T]) Change() func(context.Context, int, T, keymap.Action) (scene.ActionResult[bool], error) {
	return s.changeValue
}

func (s *Settings[T]) SetChange(value func(context.Context, int, T, keymap.Action) (scene.ActionResult[bool], error)) {
	requireMutable(s.element)
	s.keys.reset(func() {
		s.changeValue = value
		s.element.Invalidate()
	})
}
