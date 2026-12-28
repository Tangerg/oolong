package keymap

import (
	"errors"
	"slices"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

var (
	ErrChecking   = errors.New("keymap: mutation during consumer checks")
	ErrPublishing = errors.New("keymap: mutation during consumer publication")
)

type mapPhase uint8

const (
	mapIdle mapPhase = iota
	mapChecking
	mapPublishing
)

type SubscriptionConfig struct {
	// Check refuses a change by returning an error. It must not change anything.
	Check func() error
	// Publish updates what the subscriber derives from the map. It must not notify others.
	// It may be nil.
	Publish func()
	// Changed runs once every subscriber has published, and may change the map. It still
	// runs when the subscription closes or another callback panics in the meantime.
	Changed func()
}

// Subscription belongs to a subscriber. The map refers to it weakly, so it ends when the
// subscriber is gone. It belongs to the map's goroutine and must not be copied after
// first use.
type Subscription struct {
	_      identity.NoCopy
	config SubscriptionConfig
}

// Subscribe reports changes until the subscription is closed or unreachable. It panics
// if Check or Changed is nil, with [ErrChecking] inside a Check, and with
// [ErrPublishing] during publication. It returns nil for a nil Map.
func (m *Map) Subscribe(config SubscriptionConfig) *Subscription {
	if config.Check == nil || config.Changed == nil {
		panic("keymap: subscription requires Check and Changed")
	}
	if m == nil {
		return nil
	}
	m.requireIdle()
	subscription := &Subscription{config: config}
	m.subscribers.Add(subscription)
	return subscription
}

func (s *Subscription) Close() {
	if s != nil {
		s.config = SubscriptionConfig{}
	}
}

func (m *Map) checkSubscribers() []SubscriptionConfig {
	m.phase = mapChecking
	defer func() { m.phase = mapIdle }()
	var subscribers []SubscriptionConfig
	m.subscribers.Prune(func(subscription *Subscription) bool {
		if subscription.config.Changed == nil {
			return false
		}
		subscribers = append(subscribers, subscription.config)
		return true
	})
	for _, subscriber := range subscribers {
		if err := subscriber.Check(); err != nil {
			panic(err)
		}
	}
	return subscribers
}

func (m *Map) requireIdle() {
	if m == nil {
		panic("keymap: nil map")
	}
	switch m.phase {
	case mapIdle:
		return
	case mapChecking:
		panic(ErrChecking)
	case mapPublishing:
		panic(ErrPublishing)
	}
}

func (m *Map) publishChange(subscribers []SubscriptionConfig) {
	m.version = new(mapVersion)
	defer notifyChanges(subscribers)
	m.phase = mapPublishing
	defer func() { m.phase = mapIdle }()
	for _, subscriber := range slices.Backward(subscribers) {
		if subscriber.Publish != nil {
			defer subscriber.Publish()
		}
	}
}

func notifyChanges(subscribers []SubscriptionConfig) {
	for _, subscriber := range slices.Backward(subscribers) {
		defer subscriber.Changed()
	}
}
