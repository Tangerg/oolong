package program

import (
	"context"
	"errors"

	"github.com/Tangerg/oolong/ui/core/scene"
)

// Runtime is the program as the interface sees it, on the UI goroutine. Other goroutines
// get only its [Runtime.Dispatcher]. The zero value does nothing. Once Run returns or the
// builder fails, every operation ends and only the [Environment] stays readable.
type Runtime struct{ p *program }

// An operation that changes the host or starts work ends with task admission. The last
// frame may still read its canvas.
func (r *Runtime) owner() *program {
	if r.boundHost() == nil {
		return nil
	}
	return r.p
}

func (r *Runtime) boundHost() *Host {
	if r == nil || r.p == nil {
		return nil
	}
	return r.p.host.Load()
}

// Loading the binding once admits the operation. A worker already inside the host may
// finish after the program ended.
func (r *Runtime) capability[T any]() (T, error) {
	var zero T
	host := r.boundHost()
	if host == nil {
		return zero, ErrStopped
	}
	service, ok := (*host).(T)
	if !ok {
		return zero, errors.ErrUnsupported
	}
	return service, nil
}

// Environment stays readable after Run returned.
func (r *Runtime) Environment() Environment {
	if r.p == nil {
		return Environment{}
	}
	return r.p.environment
}

func (r *Runtime) Clipboard() Clipboard {
	return Clipboard{runtime: r}
}

func (r *Runtime) Session() Session { return Session{runtime: r} }

func (r *Runtime) Images() Images {
	return Images{runtime: r}
}

func (r *Runtime) Dispatcher() Dispatcher {
	p := r.owner()
	if p == nil {
		return Dispatcher{}
	}
	return Dispatcher{tasks: p.tasks}
}

func (r *Runtime) Refresh() {
	if p := r.owner(); p != nil {
		p.tasks.requestFrame()
	}
}

func (r *Runtime) Quit() {
	p := r.owner()
	if p == nil {
		return
	}
	p.quit.Store(true)
	// A parked loop has to wake up to see it.
	p.tasks.signal()
}

// Scene returns semantic access to the interface, for the UI goroutine. Other goroutines
// use it through [Dispatcher.Dispatch].
func (r *Runtime) Scene() Scene { return Scene{runtime: r} }

// Scene follows the interface of one runtime. It fails with [ErrStopped] for the zero value
// and after Run, and with [scene.ErrDetached] while there is no root.
type Scene struct{ runtime *Runtime }

func (s Scene) root() (*scene.Root, error) {
	p := s.runtime.owner()
	if p == nil {
		return nil, ErrStopped
	}
	if p.root == nil {
		return nil, scene.ErrDetached
	}
	return p.root, nil
}

// Observe must be called on the UI goroutine.
func (s Scene) Observe(query scene.Query) (scene.Observation, error) {
	root, err := s.root()
	if err != nil {
		return scene.Observation{}, err
	}
	return root.Observe(query)
}

// Invoke runs an action as human input would. It must be called on the UI goroutine.
func (s Scene) Invoke(ctx context.Context, target scene.Target, action scene.ActionID, params any) (scene.Invocation, error) {
	root, err := s.root()
	if err != nil {
		return scene.Invocation{}, err
	}
	return root.Invoke(ctx, target, action, params)
}

// Changes closes on the next change of the scene. It is nil while there is no root, and
// closed once the program ended.
func (s Scene) Changes() <-chan struct{} {
	p := s.runtime.owner()
	switch {
	case p == nil:
		return closedSignal
	case p.root == nil:
		return nil
	default:
		return p.root.Changes()
	}
}
