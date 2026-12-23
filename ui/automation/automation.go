// Package automation drives an interface through the scene that also receives the user's
// input.
package automation

import (
	"context"
	"errors"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Owner runs functions on the UI goroutine. Dispatch waits for fn. After Done has closed,
// it returns the error that the owner stopped with.
type Owner interface {
	Dispatch(ctx context.Context, fn func() error) error
	Done() <-chan struct{}
}

type Scene interface {
	Observe(query scene.Query) (scene.Observation, error)
	Invoke(ctx context.Context, target scene.Target, action scene.ActionID, params any) (scene.Invocation, error)
	Changes() <-chan struct{}
}

// Session gives access to one interface. program.Runtime is one. The type parameters let an
// implementation return its own types.
type Session[S Scene, D Owner] interface {
	Scene() S
	Dispatcher() D
}

// Driver observes and changes a scene from any goroutine except the UI goroutine.
type Driver struct {
	root  Scene
	owner Owner
}

var ErrInvalid = errors.New("automation: root and owner are required")

var (
	errNoPredicate   = errors.New("automation: Wait requires a ready predicate")
	errOwnerContract = errors.New("automation: owner accepted work after Done closed")
)

// NewDriver accepts a program.Runtime as soon as its Build runs. It returns [ErrInvalid]
// for a session without a scene or an owner.
func NewDriver[S Scene, D Owner](session Session[S, D]) (*Driver, error) {
	if identity.IsNil(session) {
		return nil, ErrInvalid
	}
	driver := &Driver{root: session.Scene(), owner: session.Dispatcher()}
	if identity.IsNil(driver.root) || identity.IsNil(driver.owner) {
		return nil, ErrInvalid
	}
	return driver, nil
}

func inTurn[T any](ctx context.Context, d *Driver, fn func() (T, error)) (T, error) {
	var result T
	err := d.owner.Dispatch(ctx, func() error {
		var err error
		result, err = fn()
		return err
	})
	return result, err
}

func (d *Driver) Observe(ctx context.Context, query scene.Query) (scene.Observation, error) {
	return inTurn(ctx, d, func() (scene.Observation, error) { return d.root.Observe(query) })
}

func (d *Driver) Find(ctx context.Context, query scene.Query, match scene.Match) (scene.Target, error) {
	observation, err := d.Observe(ctx, query)
	if err != nil {
		return scene.Target{}, err
	}
	return observation.FindUnique(match)
}

// Invoke runs an action of a target that [Driver.Observe] or [Driver.Find] has returned. It
// fails if the target has been removed since.
func (d *Driver) Invoke(ctx context.Context, target scene.Target, action scene.ActionID, params any) (scene.Invocation, error) {
	return inTurn(ctx, d, func() (scene.Invocation, error) { return d.root.Invoke(ctx, target, action, params) })
}

// Locator looks for its target again before each action, so the target cannot be out of
// date.
type Locator struct {
	driver *Driver
	query  scene.Query
	match  scene.Match
}

func (d *Driver) Locate(query scene.Query, match scene.Match) Locator {
	return Locator{driver: d, query: query, match: match}
}

// Invoke fails unless exactly one element matches.
func (l Locator) Invoke(ctx context.Context, action scene.ActionID, params any) (scene.Invocation, error) {
	return inTurn(ctx, l.driver, func() (scene.Invocation, error) {
		observation, err := l.driver.root.Observe(l.query)
		if err != nil {
			return scene.Invocation{}, err
		}
		target, err := observation.FindUnique(l.match)
		if err != nil {
			return scene.Invocation{}, err
		}
		return l.driver.root.Invoke(ctx, target, action, params)
	})
}

// Wait returns the first observation that ready accepts. It misses no change in between.
// ready runs on the calling goroutine.
func (d *Driver) Wait(ctx context.Context, query scene.Query, ready func(scene.Observation) bool) (scene.Observation, error) {
	if ready == nil {
		return scene.Observation{}, errNoPredicate
	}
	for {
		var observation scene.Observation
		var changed <-chan struct{}
		err := d.owner.Dispatch(ctx, func() error {
			var err error
			observation, err = d.root.Observe(query)
			changed = d.root.Changes()
			return err
		})
		if err != nil {
			return scene.Observation{}, err
		}
		if ready(observation) {
			return observation, nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return scene.Observation{}, context.Cause(ctx)
		case <-d.owner.Done():
			return scene.Observation{}, d.stopped(ctx)
		}
	}
}

// stopped returns the owner's own error, so that Wait reports a stop like the other
// methods.
func (d *Driver) stopped(ctx context.Context) error {
	if err := d.owner.Dispatch(ctx, func() error { return nil }); err != nil {
		return err
	}
	return errOwnerContract
}
