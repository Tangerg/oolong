package base

import (
	"slices"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/weakset"
)

// follower connects a control to a model that it shows, such as a [Value]. The control holds
// it and the model refers to it weakly, so the model does not keep the control alive.
type follower struct {
	element scene.Element
	// follow updates what the control derives from the model, before anyone hears of the change.
	// It must not notify. It may be nil.
	follow func()
	// wake runs after every follower has followed.
	wake func()
}

type followers struct{ members weakset.Set[follower] }

// add returns the follower, which the control has to hold.
func (f *followers) add(element scene.Element, follow, wake func()) *follower {
	added := &follower{element: element, follow: follow, wake: wake}
	f.members.Add(added)
	return added
}

func (f *followers) requireMutable() {
	for follower := range f.members.All() {
		requireMutable(follower.element)
	}
}

func (f *followers) follow() {
	for follower := range f.members.All() {
		if follower.follow != nil {
			follower.follow()
		}
	}
}

// wake skips except, which has told its own observers.
func (f *followers) wake(except *follower) {
	// A wake that panics must not stop the others.
	for _, follower := range slices.Backward(f.members.Live()) {
		if follower != except {
			defer follower.wake()
		}
	}
}
