package base

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/weakset"
)

// ErrValuePending reports a reply in words whose change has started but not finished.
var ErrValuePending = errors.New("base: value is waiting for its owner")

// Value owns one value that controls show and ask to change, such as a choice, a
// number, or a yes or no. The application and every control given the same Value read
// one fact, so none of them has a copy to bring up to date.
//
// [Value.Set] puts a value in force, for whoever decides what it is. [Value.Request]
// asks for one, as a key press does, and leaves the decision to [ValueConfig.Change].
//
// Construct it with [NewValue]. It is used on one UI owner sequence and must not be
// copied after first use.
type Value[T comparable] struct {
	_        identity.NoCopy
	value    T
	revision uint64
	change   func(ctx context.Context, value T) (scene.ActionState, error)
	// answers counts what Set was told, also when that was the value already in force. A
	// started request waits for the next answer and can be withdrawn until it comes.
	answers, awaited uint64
	views            weakset.Set[valueView]
	changes          subscriptions[struct{}]
}

type ValueConfig[T comparable] struct {
	Initial T
	// Change decides on a request for another value. [scene.Applied] accepts it: the
	// value is in force when the request returns, unless Change has already called Set.
	// [scene.Started] accepts work that ends with a call of Set. Until then the earlier
	// value stays in force, and a request for it arrives here too, because it withdraws
	// the one before. [scene.Unchanged] declines. An error is reported next to whatever
	// took effect. A gesture can ask many times, and the latest request counts.
	// Nil accepts every request.
	Change func(ctx context.Context, value T) (scene.ActionState, error)
}

// valueView is a control's side of the value it shows. The control keeps the view and
// the value refers to it weakly, so a control ends with its last reference.
type valueView struct {
	element scene.Element
	// follow brings what the control derives from the value in line with it. It runs
	// before anyone hears of the change and must not notify.
	follow func()
	// wake tells the control's observers of a change every view has followed.
	wake func()
}

func NewValue[T comparable](config ValueConfig[T]) *Value[T] {
	return &Value[T]{value: config.Initial, change: config.Change}
}

// Get is the value in force.
func (v *Value[T]) Get() T { return v.value }

// Revision identifies the value in force. It also tells a value that changed and came
// back from one that never changed.
func (v *Value[T]) Revision() uint64 { return v.revision }

// Set puts value in force and reports whether another one was. Every control that
// shows it has followed before any observer hears of the change. Set also ends the
// wait of a request that was started, even when it confirms the value in force. It
// panics while a control that shows the value is being presented or observed.
func (v *Value[T]) Set(value T) bool {
	v.requireMutable()
	v.answers++
	if value == v.value {
		return false
	}
	defer v.announce(nil)
	v.assign(value)
	return true
}

// Request asks for value on someone's behalf and returns what became of it. Asking for
// the value in force does nothing unless an earlier request is still waiting.
func (v *Value[T]) Request(ctx context.Context, value T) (scene.ActionState, error) {
	v.requireMutable()
	if err := context.Cause(ctx); err != nil {
		return scene.Unchanged, err
	}
	if value == v.value && v.awaited <= v.answers {
		return scene.Unchanged, nil
	}
	if v.change == nil {
		return scene.AppliedIf(v.Set(value)), nil
	}
	before := v.answers
	state, err := v.change(ctx, value)
	if invalid := state.Validate(); invalid != nil {
		return scene.Unchanged, errors.Join(err, invalid)
	}
	if v.answers == before {
		switch state {
		case scene.Applied:
			v.Set(value)
		case scene.Started:
			v.awaited = before + 1
		default:
		}
	}
	return state, err
}

// Subscribe observes completed changes on the UI owner sequence. The returned function
// removes the observer and may be called twice. It panics for a nil callback.
func (v *Value[T]) Subscribe(callback func()) func() {
	if callback == nil {
		panic("base: nil value subscriber")
	}
	return v.changes.add(func(struct{}) { callback() })
}

func (v *Value[T]) requireMutable() {
	for view := range v.views.All() {
		requireMutable(view.element)
	}
}

// show registers a control, which keeps the returned view for as long as it lives.
func (v *Value[T]) show(element scene.Element, follow, wake func()) *valueView {
	view := &valueView{element: element, follow: follow, wake: wake}
	v.views.Add(view)
	return view
}

// assign puts value in force for every view and tells no one. A control whose own
// change replaces the value as well uses it to publish the two as one, with announce.
func (v *Value[T]) assign(value T) {
	v.value = value
	v.revision++
	for view := range v.views.All() {
		view.follow()
	}
}

// announce tells observers of an assigned value. A control that has told its own is
// passed over.
func (v *Value[T]) announce(told *valueView) {
	views := v.views.Live()
	v.changes.publish(struct{}{}, func() {
		// Register every wake before the first can interrupt delivery.
		for _, view := range slices.Backward(views) {
			if view != told {
				defer view.wake()
			}
		}
	})
}

// action lets automation ask for a value the control offers.
func (v *Value[T]) action(offers func(value T) bool) scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[T, T]{
		ID: scene.ActionSetValue, Label: "Set value",
		Availability: func(value T) scene.Availability {
			if !offers(value) {
				return scene.Unavailable(unavailableValue)
			}
			return scene.Availability{}
		},
		Run: func(ctx context.Context, value T) (scene.ActionResult[T], error) {
			state, err := v.Request(ctx, value)
			return scene.ActionResult[T]{State: state, Value: v.value}, err
		},
	}).Binding()
}

// reply asks for a value given in words. Anything short of the value being in force is
// out of the speaker's hands, whatever the owner did.
func (v *Value[T]) reply(value T) error {
	state, err := v.Request(context.Background(), value)
	if err == nil && state == scene.Started {
		err = ErrValuePending
	}
	switch {
	case err != nil:
		return fmt.Errorf("%w: %w", ErrReplyUnavailable, err)
	case v.value != value:
		return fmt.Errorf("%w: its owner kept another value", ErrReplyUnavailable)
	default:
		return nil
	}
}
