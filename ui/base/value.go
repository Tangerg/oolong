package base

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// ErrValuePending reports a reply whose change has started but is not finished.
var ErrValuePending = errors.New("base: value is waiting for its owner")

// Value holds one value that controls show and ask to change. All controls with the same
// Value stay in step. [Value.Set] changes the value, and [Value.Request] asks for it as a
// user does, with Change in [ValueConfig] deciding. Create it with [NewValue] and use it on
// the UI goroutine. A Value must not be copied after first use.
type Value[T comparable] struct {
	_        identity.NoCopy
	value    T
	revision uint64
	change   func(ctx context.Context, value T) (scene.ActionState, error)
	// answers counts the calls of Set, even with the same value. A started request waits
	// until it reaches awaited.
	answers, awaited uint64
	followers        followers
	changes          subscriptions[struct{}]
}

type ValueConfig[T comparable] struct {
	Initial T
	// Change decides about a request. [scene.Applied] accepts it, and the value is set
	// unless Change has set one itself. [scene.Started] means that a call of Set will
	// follow. Until then the old value stays, and a request for the old value is passed on
	// too, because it withdraws the first one. [scene.Unchanged] declines. An error can
	// come with any of these. Nil accepts everything.
	Change func(ctx context.Context, value T) (scene.ActionState, error)
}

func NewValue[T comparable](config ValueConfig[T]) *Value[T] {
	return &Value[T]{value: config.Initial, change: config.Change}
}

func (v *Value[T]) Get() T { return v.value }

// Revision grows with every change, so that a change back to the old value is noticed too.
func (v *Value[T]) Revision() uint64 { return v.revision }

// Set changes the value and reports whether it was another one. All controls are up to date
// before any subscriber hears of it. Setting the same value also answers a request that is
// waiting.
func (v *Value[T]) Set(value T) bool {
	v.followers.requireMutable()
	v.answers++
	if value == v.value {
		return false
	}
	defer v.announce(nil)
	v.assign(value)
	return true
}

// Request asks for value and returns what became of it. Asking for the present value does
// nothing, unless an earlier request is still waiting.
func (v *Value[T]) Request(ctx context.Context, value T) (scene.ActionState, error) {
	v.followers.requireMutable()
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

// Subscribe calls callback on the UI goroutine after every change. The result ends the
// subscription. A nil callback panics.
func (v *Value[T]) Subscribe(callback func()) func() {
	if callback == nil {
		panic("base: nil value subscriber")
	}
	return v.changes.add(func(struct{}) { callback() })
}

// assign updates the controls but notifies nobody. A control that changes together with the
// value publishes both at once and then calls announce.
func (v *Value[T]) assign(value T) {
	v.value = value
	v.revision++
	v.followers.follow()
}

// announce notifies everyone except the observers of told, which has notified them itself.
func (v *Value[T]) announce(told *follower) {
	v.changes.publish(struct{}{}, func() { v.followers.wake(told) })
}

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

// reply returns [ErrReplyUnavailable] if the value did not take effect, because other words
// would not help.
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
