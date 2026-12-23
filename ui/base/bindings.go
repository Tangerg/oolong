package base

import (
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Bindings connects a control to its keys: the key map, a sequence in progress and the
// action that a finished sequence runs. Help text can ask it which keys work.
//
// A sequence in progress ends when focus moves, when a modal covers the control, or when
// the item it was typed at is no longer the current one. A Bindings must not be copied.
type Bindings struct {
	_ identity.NoCopy
	bindingsConfig
	subscription *keymap.Subscription
	matcher      keymap.Matcher
	// aimed is the subject after the last key. If something else has changed it since, a
	// sequence in progress ends.
	aimed uint64
}

type bindingsConfig struct {
	element scene.Element
	// keys may be nil, which uses defaults.
	keys     *keymap.Map
	defaults func() *keymap.Map
	do       func(keymap.Action) bool
	// typed handles a key that the map does not bind. It may be nil.
	typed func(input.Key) bool
	// live reports whether the control answers keys at the moment. Nil means always.
	live func() bool
	// subject identifies what an action applies to, such as the current item. Nil means the
	// whole control.
	subject func() uint64
}

func newBindings(config bindingsConfig) *Bindings {
	if config.subject == nil {
		config.subject = func() uint64 { return 0 }
	}
	b := &Bindings{bindingsConfig: config}
	b.follow(config.keys)
	return b
}

// Map returns the custom key map, or nil while the defaults are in use.
func (b *Bindings) Map() *keymap.Map { return b.keys }

// SetMap replaces the key map and ends a sequence in progress. Nil restores the
// defaults. Controls can share a map, and each follows its changes.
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

// Keys returns the sequences that run action.
func (b *Bindings) Keys(action keymap.Action) []input.Keys { return b.effective().Keys(action) }

// Handle passes key to the control and reports whether it used it. The scene does this
// for the focused control. Call it for another one, such as the result list below a
// search field.
func (b *Bindings) Handle(key input.Key) bool {
	if !b.takes(key) {
		return false
	}
	lease := b.element.KeyboardLease()
	matched, handled := b.matcher.Handle(b.effective(), key, lease.Valid, b.under(lease))
	if !matched && b.typed != nil {
		return b.typed(key)
	}
	return handled
}

// Answer is [Bindings.Handle] as a scene handler, for an element around this control and
// another one. As the element's Shortcut it gets a key before the other control, and as
// its Handle after.
func (b *Bindings) Answer(event scene.Event) scene.EventResult {
	key, ok := event.Input().(input.Key)
	return event.Result(ok && b.Handle(key))
}

// resume is the Shortcut of a control that contains others. Without it, the next key of
// its sequence would go to them first, and an editor would type it.
func (b *Bindings) resume(event scene.Event) scene.EventResult {
	key, ok := event.Input().(input.Key)
	if !ok || len(b.matcher.Keys()) == 0 || !b.takes(key) {
		return scene.EventResult{}
	}
	lease := b.element.KeyboardLease()
	return event.Result(b.matcher.Continue(b.effective(), key, lease.Valid, b.under(lease)))
}

// takes also ends a sequence whose subject has changed.
func (b *Bindings) takes(key input.Key) bool {
	requireMutable(b.element)
	if !key.Down() || b.live != nil && !b.live() {
		return false
	}
	if b.aimed != b.subject() {
		b.reset(nil)
		b.aimed = b.subject()
	}
	return true
}

func (b *Bindings) under(lease scene.KeyboardLease) func(keymap.Action) bool {
	return func(action keymap.Action) bool { return b.run(action, lease) }
}

// run checks the subject again, because a timeout can finish a sequence later.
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

func (b *Bindings) effective() *keymap.Map {
	if b.keys != nil {
		return b.keys
	}
	return b.defaults()
}

func (b *Bindings) follow(keys *keymap.Map) {
	b.subscription.Close()
	b.keys, b.subscription = keys, nil
	if keys == nil {
		return
	}
	var subscription *keymap.Subscription
	subscription = keys.Subscribe(keymap.SubscriptionConfig{
		Check: b.element.CheckMutation,
		// A closed subscription can still get a change whose delivery had begun.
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

// reset applies change and then ends a sequence in progress. It returns false if
// something has replaced that change meanwhile.
func (b *Bindings) reset(change func()) bool { return b.matcher.Reset(change) }
