package base

import (
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Bindings is the keyboard side of one control: the key map it reads, the sequence a
// user has begun, and the action a finished sequence runs. Every control returns its
// own, so help asks the control which keys work instead of describing a second map.
//
// A sequence acts under the keyboard route that typed it, on the item it was typed
// at. Moving focus, covering the control with a modal or moving its cursor revokes a
// sequence that is still waiting for a key or a timeout. A Bindings must not be
// copied: its control and its map share one live identity.
type Bindings struct {
	_ identity.NoCopy
	bindingsConfig
	subscription *keymap.Subscription
	matcher      keymap.Matcher
	// aimed is the subject the latest key or its action left. A subject moved by
	// anything else, such as a click, revokes a sequence still waiting.
	aimed *byte
}

// bindingsConfig is what a control supplies once, with the element it has built.
type bindingsConfig struct {
	element scene.Element
	// keys is the control's own map. Nil reads defaults.
	keys     *keymap.Map
	defaults func() *keymap.Map
	do       func(keymap.Action) bool
	// typed answers a key the map does not bind. Nil declines it.
	typed func(input.Key) bool
	// live reports whether the control answers any key at present. Nil always does.
	live func() bool
	// subject identifies what an action applies to, such as the item under a cursor.
	// Nil applies every action to the whole control.
	subject func() *byte
}

func newBindings(config bindingsConfig) *Bindings {
	if config.subject == nil {
		config.subject = func() *byte { return nil }
	}
	b := &Bindings{bindingsConfig: config}
	b.follow(config.keys)
	return b
}

// Map is the map set for this control, or nil while it reads its defaults.
func (b *Bindings) Map() *keymap.Map { return b.keys }

// SetMap replaces the control's map and abandons a sequence in progress. Nil restores
// the defaults. Controls may share one map: each follows its changes. SetMap panics
// during scene presentation or observation.
func (b *Bindings) SetMap(keys *keymap.Map) {
	requireMutable(b.element)
	if b.keys == keys {
		return
	}
	b.reset(func() {
		b.follow(keys)
		b.element.Invalidate()
	})
}

// Keys returns the sequences that run action, defaults included.
func (b *Bindings) Keys(action keymap.Action) []input.Keys { return b.effective().Keys(action) }

// Handle answers key as the control does when it has focus, reporting whether it used
// the key. The scene delivers keys to the focused control; a composition that keeps
// focus on one control calls Handle to pass a key to another, such as from a search
// field to the matches below it. It panics during scene presentation or observation.
func (b *Bindings) Handle(key input.Key) bool {
	requireMutable(b.element)
	if !key.Down() || b.live != nil && !b.live() {
		return false
	}
	if b.aimed != b.subject() {
		b.reset(nil)
		b.aimed = b.subject()
	}
	lease := b.element.KeyboardLease()
	matched, handled := b.matcher.Handle(b.effective(), key, lease.Valid, func(action keymap.Action) bool {
		return b.run(action, lease)
	})
	if !matched && b.typed != nil {
		return b.typed(key)
	}
	return handled
}

// run performs the action of a finished sequence. A delayed one still has to find the
// subject it was typed at.
func (b *Bindings) run(action keymap.Action, lease scene.KeyboardLease) bool {
	if b.aimed != b.subject() {
		return false
	}
	var handled bool
	switch action {
	case FocusNext:
		handled = lease.FocusNext()
	case FocusPrev:
		handled = lease.FocusPrev()
	default:
		handled = b.do(action)
	}
	b.aimed = b.subject()
	return handled
}

// answer is the event handler of a control that takes keys and no pointer.
func (b *Bindings) answer(event scene.Event) scene.EventResult {
	key, ok := event.Input().(input.Key)
	return event.Result(ok && b.Handle(key))
}

func (b *Bindings) effective() *keymap.Map {
	if b.keys != nil {
		return b.keys
	}
	return b.defaults()
}

// follow publishes changes of a custom map through this control. The defaults are
// immutable, so there is nothing to follow while the control reads them.
func (b *Bindings) follow(keys *keymap.Map) {
	b.subscription.Close()
	b.keys, b.subscription = keys, nil
	if keys == nil {
		return
	}
	var subscription *keymap.Subscription
	subscription = keys.Subscribe(keymap.SubscriptionConfig{
		Check: b.element.CheckMutation,
		// Closing a subscription does not remove it from an already committed delivery.
		Publish: func() {
			if b.subscription == subscription {
				b.element.Invalidate()
			}
		},
		Changed: func() {
			if b.subscription == subscription {
				b.matcher.ResetStale(nil)
			}
		},
	})
	b.subscription = subscription
}

// reset abandons a sequence in progress around change, so its cancellation observes
// the completed change. It reports whether nothing superseded that change meanwhile.
func (b *Bindings) reset(change func()) bool { return b.matcher.Reset(change) }

// focusChange runs change for a focus notification. Losing focus also abandons a
// sequence in progress.
func (b *Bindings) focusChange(has bool, change func()) {
	if has {
		change()
		return
	}
	b.reset(change)
}
