package scene

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// ActionID names an operation, whatever key is bound to it.
type ActionID string

const (
	ActionActivate  ActionID = "activate"
	ActionSubmit    ActionID = "submit"
	ActionDismiss   ActionID = "dismiss"
	ActionSetValue  ActionID = "set-value"
	ActionFill      ActionID = "fill"
	ActionSelect    ActionID = "select"
	ActionExpand    ActionID = "expand"
	ActionCollapse  ActionID = "collapse"
	ActionIncrement ActionID = "increment"
	ActionDecrement ActionID = "decrement"
	ActionUndo      ActionID = "undo"
	ActionRedo      ActionID = "redo"
)

type ActionState uint8

const (
	Unchanged ActionState = iota
	Applied
	Started
)

// AppliedIf is the outcome of an action that has finished: Applied if it changed anything.
func AppliedIf(changed bool) ActionState {
	if changed {
		return Applied
	}
	return Unchanged
}

func (s ActionState) Validate() error {
	if s > Started {
		return fmt.Errorf("%w: unknown action state %d", ErrInvalid, s)
	}
	return nil
}

// ActionResult is what took effect, even if a later part of the operation failed.
type ActionResult[T any] struct {
	State ActionState
	Value T
}

// Availability says whether an operation can run now, and why not. The zero value is
// available. The operation checks it again before it runs.
type Availability struct{ reason string }

// Unavailable panics for an empty reason, which would mean available.
func Unavailable(reason string) Availability {
	if reason == "" {
		panic("scene: an unavailable operation requires a reason")
	}
	return Availability{reason: strings.Clone(reason)}
}

func (a Availability) Disabled() bool { return a.reason != "" }

func (a Availability) Reason() string { return a.reason }

// ActionConfig describes an operation. Its Availability function must be pure.
type ActionConfig[P, R any] struct {
	ID           ActionID
	Label        string
	Availability func(P) Availability
	Run          func(context.Context, P) (ActionResult[R], error)
}

// Action is an operation with typed parameters and result.
type Action[P, R any] struct{ config ActionConfig[P, R] }

// NewAction panics for an empty identifier or a nil handler.
func NewAction[P, R any](cfg ActionConfig[P, R]) *Action[P, R] {
	if cfg.ID == "" || cfg.Run == nil {
		panic("scene: action requires an identifier and handler")
	}
	cfg.ID = ActionID(strings.Clone(string(cfg.ID)))
	cfg.Label = strings.Clone(cfg.Label)
	return &Action[P, R]{config: cfg}
}

func (a *Action[P, R]) Availability(params P) Availability {
	if a.config.Availability != nil {
		return a.config.Availability(params)
	}
	return Availability{}
}

// Invoke runs the operation if it is available. If ctx has ended it returns the cause
// instead.
func (a *Action[P, R]) Invoke(ctx context.Context, params P) (ActionResult[R], error) {
	var zero ActionResult[R]
	if err := context.Cause(ctx); err != nil {
		return zero, err
	}
	if err := a.check(params); err != nil {
		return zero, err
	}
	return a.run(ctx, params)
}

func (a *Action[P, R]) check(params P) error {
	if available := a.Availability(params); available.Disabled() {
		return &UnavailableError{Action: a.ID(), Reason: available.Reason()}
	}
	return nil
}

func (a *Action[P, R]) run(ctx context.Context, params P) (ActionResult[R], error) {
	var zero ActionResult[R]
	if err := context.Cause(ctx); err != nil {
		return zero, err
	}
	result, err := a.config.Run(ctx, params)
	if stateErr := result.State.Validate(); stateErr != nil {
		return zero, errors.Join(err, stateErr)
	}
	return result, err
}

func (a *Action[P, R]) ID() ActionID { return a.config.ID }

// ActionBinding is an [Action] without its types, for discovery and automation.
type ActionBinding struct {
	id        ActionID
	label     string
	parameter reflect.Type
	result    reflect.Type
	// Only an action without parameters can be asked before it is called.
	discover func() Availability
	invoke   func(context.Context, *Root, any) (Invocation, error)
}

// Invocation is the result of an [ActionBinding].
type Invocation struct {
	State ActionState
	Value any
}

var (
	ErrActionNotFound = errors.New("scene: action not found")
	ErrArgument       = errors.New("scene: action parameter has the wrong type")
)

// UnavailableError says why a target or an operation cannot run now.
type UnavailableError struct {
	Action ActionID
	Reason string
}

func (e *UnavailableError) Error() string {
	return fmt.Sprintf("scene: %s unavailable: %s", e.Action, e.Reason)
}
func (e *UnavailableError) Unwrap() error { return ErrUnavailable }

// Binding returns a for automation, which must pass parameters of exactly type P.
func (a *Action[P, R]) Binding() ActionBinding {
	parameter := reflect.TypeFor[P]()
	var discover func() Availability
	if parameter.Kind() == reflect.Struct && parameter.NumField() == 0 {
		discover = func() Availability {
			var unit P
			return a.Availability(unit)
		}
	}
	acceptsNil := discover != nil || nilable(parameter.Kind())
	return ActionBinding{
		id: a.config.ID, label: a.config.Label,
		parameter: parameter, result: reflect.TypeFor[R](), discover: discover,
		invoke: func(ctx context.Context, root *Root, value any) (Invocation, error) {
			params, ok := value.(P)
			if !ok && (value != nil || !acceptsNil) {
				return Invocation{}, fmt.Errorf("%w: expected %s, got %T", ErrArgument, parameter, value)
			}
			if err := root.project(func() error { return a.check(params) }); err != nil {
				return Invocation{}, err
			}
			result, err := a.run(ctx, params)
			return Invocation{State: result.State, Value: result.Value}, err
		},
	}
}

func nilable(kind reflect.Kind) bool {
	switch kind {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice, reflect.UnsafePointer:
		return true
	default:
		return false
	}
}

func (a ActionBinding) ID() ActionID { return a.id }

// Invoke runs an action of a target that is attached, enabled and not behind a modal
// layer. If ctx has ended it returns the cause instead.
func (r *Root) Invoke(ctx context.Context, target Target, action ActionID, params any) (Invocation, error) {
	if err := r.mutable(); err != nil {
		return Invocation{}, err
	}
	if err := context.Cause(ctx); err != nil {
		return Invocation{}, err
	}
	n := r.resolve(target)
	if n == nil {
		return Invocation{}, ErrStale
	}
	if !r.allowed(n) {
		return Invocation{}, ErrUnavailable
	}
	for _, binding := range n.config.Actions {
		if binding.id != action {
			continue
		}
		result, err := binding.invoke(ctx, r, params)
		// Always settle, even if the action already advanced the revision: moving focus does
		// that without settling modal layers.
		if result.State != Unchanged {
			r.Changed()
		}
		return result, err
	}
	return Invocation{}, ErrActionNotFound
}
