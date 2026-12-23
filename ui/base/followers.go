package base

import (
	"slices"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/weakset"
)

// follower is a control's side of a model it shows and does not own: the value of a
// [Value], or the text and cursor of an [Editor]. The control keeps the follower and
// the model refers to it weakly, so a control ends with its last reference however long
// the model lives.
type follower struct {
	element scene.Element
	// follow brings what the control derives from the model in line with it. It runs
	// before anyone hears of the change and must not notify. Nil derives nothing.
	follow func()
	// wake tells the control of a change that every follower has followed.
	wake func()
}

// followers are the controls that show one model.
type followers struct{ members weakset.Set[follower] }

// add registers a control, which keeps the returned follower for as long as it lives.
func (f *followers) add(element scene.Element, follow, wake func()) *follower {
	added := &follower{element: element, follow: follow, wake: wake}
	f.members.Add(added)
	return added
}

// requireMutable refuses a change of the model while a control that would follow it is
// being presented or observed.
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

// wake tells every control except the one that has told its own observers.
func (f *followers) wake(except *follower) {
	// Register every wake before the first can interrupt delivery.
	for _, follower := range slices.Backward(f.members.Live()) {
		if follower != except {
			defer follower.wake()
		}
	}
}
