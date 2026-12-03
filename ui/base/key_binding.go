package base

import (
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Each control matches, rebinds and cancels one keyboard sequence. A custom map
// publishes binding changes to every attached control that uses it.
type keyBinding struct {
	keymap.Matcher
	current      *keymap.Map
	subscription *keymap.Subscription
}

// resolve is the map its consumer handles keys with: the consumer's own map, or
// its immutable defaults when none is set.
func (b *keyBinding) resolve(defaults func() *keymap.Map) *keymap.Map {
	if b.current != nil {
		return b.current
	}
	return defaults()
}

// A control's bound actions run under the keyboard ownership captured at input.
func (b *keyBinding) handle(event input.Event, owner *scene.Element, defaults func() *keymap.Map, do func(keymap.Action) bool) bool {
	key, ok := event.(input.Key)
	if !ok {
		return false
	}
	_, handled := b.match(defaults, key, keyboardReceipt(owner), do)
	return handled
}

func (b *keyBinding) match(defaults func() *keymap.Map, key input.Key, current func() bool, do func(keymap.Action) bool) (bool, bool) {
	return b.Matcher.Handle(b.resolve(defaults), key, current, do)
}

// containerKey answers a key that reached a container: focus traversal first,
// under the container's keyboard lease, then the container's own actions.
func (b *keyBinding) containerKey(event scene.Event, element scene.Element, defaults func() *keymap.Map, do func(keymap.Action) bool) scene.EventResult {
	key, ok := event.Input().(input.Key)
	if !ok {
		return scene.EventResult{}
	}
	lease := element.KeyboardLease()
	_, handled := b.match(defaults, key, lease.Valid, func(action keymap.Action) bool {
		switch action {
		case FocusNext:
			return lease.FocusNext()
		case FocusPrev:
			return lease.FocusPrev()
		default:
			return do(action)
		}
	})
	return scene.EventResult{Consumed: handled}
}

// bound is what the effective map binds to action, defaults included, so help text
// describes exactly the keys that work.
func (b *keyBinding) bound(defaults func() *keymap.Map, action keymap.Action) []input.Keys {
	return b.resolve(defaults).Keys(action)
}

func (b *keyBinding) attach(element scene.Element) {
	if b.current == nil || b.subscription != nil || element.IsZero() {
		return
	}
	var subscription *keymap.Subscription
	subscription = b.current.Subscribe(keymap.SubscriptionConfig{
		Check: element.CheckMutation,
		Publish: func() {
			if b.subscription == subscription {
				element.Invalidate()
			}
		},
		Changed: func() {
			// Closing a lease does not remove it from an already committed delivery.
			if b.subscription != subscription {
				return
			}
			b.ResetStale(nil)
		},
	})
	b.subscription = subscription
}

// focusChange applies a focus notification. Losing focus abandons a partially
// typed key sequence, around the owner's own change so its cancellation observes it.
func (b *keyBinding) focusChange(has bool, change func()) {
	if has {
		change()
		return
	}
	b.Reset(change)
}

func (b *keyBinding) set(element scene.Element, next *keymap.Map) {
	requireMutable(element)
	if b.current == next {
		return
	}
	b.Reset(func() {
		if b.subscription != nil {
			b.subscription.Close()
			b.subscription = nil
		}
		b.current = next
		b.attach(element)
		element.Invalidate()
	})
}
