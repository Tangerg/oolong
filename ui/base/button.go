package base

import (
	"context"
	"strings"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// ButtonConfig describes a button. When Activate returns Started, the work has begun but
// has not finished.
type ButtonConfig struct {
	Key, Label string
	// Keys may be nil, which uses [DefaultActivationKeys].
	Keys         *keymap.Map
	Availability func() scene.Availability
	Activate     func(context.Context) (scene.ActionResult[struct{}], error)
}

// Button runs one action by key, by pointer or for automation. It must not be copied
// after first use.
type Button struct {
	label    string
	element  scene.Element
	action   *scene.Action[struct{}, struct{}]
	pointer  Pointer
	feedback requestFeedback
	keys     *Bindings
}

// NewButton creates a button. Without Activate it is disabled.
func NewButton(config ButtonConfig) *Button {
	b := &Button{label: strings.Clone(config.Label)}
	activate, availability := config.Activate, config.Availability
	b.action = scene.NewAction(scene.ActionConfig[struct{}, struct{}]{
		ID: scene.ActionActivate, Label: "Activate",
		Availability: func(struct{}) scene.Availability {
			if activate == nil {
				return scene.Unavailable("no action")
			}
			if availability != nil {
				return readProjection(b.element, availability)
			}
			return scene.Availability{}
		},
		Run: func(ctx context.Context, _ struct{}) (scene.ActionResult[struct{}], error) {
			return activate(ctx)
		},
	})
	b.element = scene.NewElement(scene.ElementConfig{
		Key:       config.Key,
		Focusable: always,
		Enabled:   func() bool { return !b.action.Availability(struct{}{}).Disabled() },
		Measure: func(axis layout.Axis, _ int) int {
			if axis == layout.Down {
				return 1
			}
			return text.Width(b.label)
		},
		Paint: b.Draw,
		FocusChanged: func(has bool) {
			if !has {
				b.pointer.Left()
				b.keys.reset(nil)
			}
		},
		Handle: b.handleEvent,
		Semantics: func() scene.Semantic {
			return withFeedback(scene.Semantic{Role: scene.RoleButton, Name: b.label}, b.Error())
		},
		Actions: []scene.ActionBinding{b.action.Binding()},
	})
	b.keys = newBindings(bindingsConfig{element: b.element, keys: config.Keys, defaults: activationKeys, do: b.Do})
	return b
}

func (b *Button) handleEvent(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok {
		return b.keys.Answer(event)
	}
	held := b.pointer.gesture(event, mouse)
	if held && b.pointer.Clicked(input.ButtonLeft) {
		b.Do(Activate)
	}
	return event.Result(held)
}

func (b *Button) Element() scene.Element { return b.element }

// Bindings uses [DefaultActivationKeys] until a map is set.
func (b *Button) Bindings() *Bindings { return b.keys }

func (b *Button) Label() string { return b.label }

func (b *Button) SetLabel(label string) {
	setting.AssignText(b.element, &b.label, label)
}

func (b *Button) Availability() scene.Availability { return b.action.Availability(struct{}{}) }

// Press activates the button and returns the error of its action.
func (b *Button) Press(ctx context.Context) (scene.ActionResult[struct{}], error) {
	requireMutable(b.element)
	result, err := b.action.Invoke(ctx, struct{}{})
	if result.State != scene.Unchanged {
		b.element.Invalidate()
	}
	return result, err
}

// Error returns the error of the last activation by key or pointer. [Button.Press] and
// automation get theirs directly.
func (b *Button) Error() error { return b.feedback.err }

func (b *Button) HeightForWidth(int) int { return 1 }

func (b *Button) Draw(frame scene.Frame) {
	b.Stage(frame)
	text.Of(b.label, Look{}.Text).Draw(frame.View, 0, 0)
}

// Stage sets the pointer area of this frame, for a look that draws the button itself.
func (b *Button) Stage(frame scene.Frame) {
	requireProjection(b.element, frame)
	b.pointer.Stage(frame, frame.Bounds())
}

// Do activates the button and reports whether the action was available. An error goes to
// [Button.Error].
func (b *Button) Do(action keymap.Action) bool {
	return action == Activate && b.feedback.run(b.element, func() (scene.ActionState, error) {
		result, err := b.action.Invoke(context.Background(), struct{}{})
		return result.State, err
	})
}
