// Package keymap maps sequences of keystrokes to named actions. A [Map] holds the
// bindings and a [Matcher] the progress of one sequence, so matchers can share a Map.
package keymap

import (
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/retention"
	"github.com/Tangerg/oolong/ui/internal/weakset"
)

// Action names an operation. The empty action means none.
type Action string

func (a Action) String() string { return string(a) }

func requireAction(action Action) {
	if action == "" {
		panic("keymap: empty action")
	}
}

const DefaultTimeout = time.Second

// Resolver calls resolve after wait, on the goroutine that calls [Matcher.Handle]. The
// returned function cancels it, and a call that comes after that is harmless.
type Resolver func(wait time.Duration, resolve func()) (cancel func())

type Binding struct {
	Keys   input.Keys
	Action Action
}

func (b Binding) String() string { return b.Keys.String() + " " + b.Action.String() }

func newBinding(action Action, keys input.Keys) Binding {
	for _, chord := range keys {
		if err := chord.Validate(); err != nil {
			panic(err)
		}
	}
	return Binding{Keys: slices.Clone(keys), Action: Action(strings.Clone(action.String()))}
}

// Map binds chord sequences to actions. The zero value is empty, and a nil *Map reads
// as empty. A Map must not be copied after first use.
//
// A change needs the consent of every subscriber: it panics with the error of a Check
// that refuses. Then every subscriber publishes before the first Changed runs. Changing
// or subscribing panics with [ErrChecking] inside a Check and with [ErrPublishing] during
// publication. Setters panic for a nil Map.
type Map struct {
	_ identity.NoCopy

	pressOnly       map[Action]bool
	sequenceTimeout time.Duration
	resolver        Resolver
	bound           []Binding
	root            trieNode
	version         *mapVersion
	subscribers     weakset.Set[Subscription]
	phase           mapPhase
}

// mapVersion lasts until the bindings change.
type mapVersion struct{ _ byte }

// Bind binds keys to action, in place of any other action of the same sequence. No keys
// and a binding that exists change nothing. An empty action and an invalid chord panic.
func (m *Map) Bind(action Action, keys ...input.Chord) {
	m.requireIdle()
	requireAction(action)
	if len(keys) == 0 {
		return
	}
	node := m.follow(keys)
	if prior, _ := m.actionAt(node); prior == action {
		return
	}
	binding := newBinding(action, keys)
	subscribers := m.checkSubscribers()
	bound, indexed := m.bound, len(m.bound)
	if node != nil && node.slot != 0 {
		bound = slices.Delete(bound, node.slot-1, node.slot)
		indexed = 0
	}
	m.installBindings(append(bound, binding), indexed, subscribers)
}

func (m *Map) Unbind(keys ...input.Chord) bool {
	m.requireIdle()
	node := m.root.follow(keys)
	if node == nil || node.slot == 0 {
		return false
	}
	subscribers := m.checkSubscribers()
	bound := slices.Delete(m.bound, node.slot-1, node.slot)
	m.installBindings(retention.Trim(bound), 0, subscribers)
	return true
}

// Rebind replaces every sequence of action in one change, keeping the given order. A
// sequence of another action moves to this one, empty sequences are ignored and none at
// all unbinds the action. An empty action and an invalid chord panic.
func (m *Map) Rebind(action Action, sequences ...input.Keys) {
	m.requireIdle()
	requireAction(action)
	var replacement []Binding
	for _, keys := range sequences {
		if len(keys) == 0 || slices.ContainsFunc(replacement, func(binding Binding) bool { return slices.Equal(binding.Keys, keys) }) {
			continue
		}
		replacement = append(replacement, newBinding(action, keys))
	}
	bound := slices.DeleteFunc(slices.Clone(m.bound), func(binding Binding) bool {
		return binding.Action == action || slices.ContainsFunc(replacement, func(next Binding) bool { return slices.Equal(next.Keys, binding.Keys) })
	})
	bound = append(bound, replacement...)
	if slices.EqualFunc(bound, m.bound, func(a, b Binding) bool { return a.Action == b.Action && slices.Equal(a.Keys, b.Keys) }) {
		return
	}
	subscribers := m.checkSubscribers()
	m.installBindings(retention.Trim(bound), 0, subscribers)
}

// KeysAfter returns the sequences of action that still reach m when earlier maps take
// the keys they match, prefixes of longer sequences included.
func (m *Map) KeysAfter(action Action, earlier ...*Map) []input.Keys {
	return slices.DeleteFunc(m.Keys(action), func(keys input.Keys) bool {
		return slices.ContainsFunc(earlier, func(before *Map) bool {
			return before != nil && before.follow(keys[:1]) != nil
		})
	})
}

// Keys returns copies of the sequences bound to action, in binding order.
func (m *Map) Keys(action Action) []input.Keys {
	if m == nil {
		return nil
	}
	var keys []input.Keys
	for _, binding := range m.bound {
		if binding.Action == action {
			keys = append(keys, slices.Clone(binding.Keys))
		}
	}
	return keys
}

// Bindings returns a copy of every binding, in binding order.
func (m *Map) Bindings() []Binding {
	if m == nil {
		return nil
	}
	bindings := make([]Binding, len(m.bound))
	for i, binding := range m.bound {
		bindings[i] = Binding{
			Keys:   slices.Clone(binding.Keys),
			Action: binding.Action,
		}
	}
	return bindings
}

// Continuations returns copies of the bindings that prefix can still complete, in
// binding order and with their whole sequence. A binding of prefix itself is not one.
func (m *Map) Continuations(prefix input.Keys) []Binding {
	if m == nil {
		return nil
	}
	var continuations []Binding
	for _, binding := range m.bound {
		if len(binding.Keys) > len(prefix) && slices.Equal(binding.Keys[:len(prefix)], prefix) {
			continuations = append(continuations, Binding{Keys: slices.Clone(binding.Keys), Action: binding.Action})
		}
	}
	return continuations
}

func (m *Map) Action(keys ...input.Chord) (Action, bool) {
	return m.actionAt(m.follow(keys))
}

func (m *Map) suppresses(key input.Key, action Action) bool {
	return key.Transition == input.Repeat && m.pressOnly[action]
}

// SetPressOnly makes a repeated stroke use up its binding without running the action.
// It takes a terminal that reports repeats.
func (m *Map) SetPressOnly(action Action, enabled bool) {
	m.requireIdle()
	requireAction(action)
	if m.pressOnly[action] == enabled {
		return
	}
	subscribers := m.checkSubscribers()
	if enabled {
		if m.pressOnly == nil {
			m.pressOnly = make(map[Action]bool)
		}
		m.pressOnly[Action(strings.Clone(action.String()))] = true
	} else {
		delete(m.pressOnly, action)
	}
	m.publishChange(subscribers)
}

func (m *Map) actionAt(node *trieNode) (Action, bool) {
	if node == nil || node.slot == 0 {
		return "", false
	}
	return m.bound[node.slot-1].Action, true
}

type trieNode struct {
	next map[input.Chord]*trieNode
	slot int // One-based position in Map.bound. Zero is a prefix without an action.
}

func (m *Map) matchKey(prefix input.Keys, key input.Key) (*trieNode, input.Chord) {
	if parent := m.follow(prefix); parent != nil {
		for chord := range key.ShortcutChords() {
			if child := parent.next[chord]; child != nil {
				return child, chord
			}
		}
	}
	return nil, input.Chord{}
}

func (m *Map) follow(keys input.Keys) *trieNode {
	if m == nil {
		return nil
	}
	return m.root.follow(keys)
}

func (node *trieNode) follow(keys input.Keys) *trieNode {
	for _, chord := range keys {
		node = node.next[chord]
		if node == nil {
			return nil
		}
	}
	return node
}

// Appending keeps the existing slots. Any other change indexes all bindings again.
func (m *Map) installBindings(bound []Binding, indexed int, subscribers []SubscriptionConfig) {
	m.bound = bound
	if indexed == 0 {
		m.root = trieNode{}
	}
	for i := indexed; i < len(bound); i++ {
		node := &m.root
		for _, chord := range bound[i].Keys {
			if node.next == nil {
				node.next = make(map[input.Chord]*trieNode)
			}
			child := node.next[chord]
			if child == nil {
				child = &trieNode{}
				node.next[chord] = child
			}
			node = child
		}
		node.slot = i + 1
	}
	m.publishChange(subscribers)
}

func (m *Map) Timeout() time.Duration {
	if m != nil && m.sequenceTimeout > 0 {
		return m.sequenceTimeout
	}
	return DefaultTimeout
}

// SetTimeout drops pending sequences. Zero or less means [DefaultTimeout].
func (m *Map) SetTimeout(timeout time.Duration) {
	m.requireIdle()
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if m.Timeout() == timeout {
		return
	}
	subscribers := m.checkSubscribers()
	m.sequenceTimeout = timeout
	m.publishChange(subscribers)
}

func (m *Map) Resolver() Resolver {
	if m == nil {
		return nil
	}
	return m.resolver
}

// SetResolver drops pending sequences. Without a resolver only another key settles a
// sequence that is also the prefix of a longer one.
func (m *Map) SetResolver(resolver Resolver) {
	m.requireIdle()
	if m.resolver == nil && resolver == nil {
		return
	}
	subscribers := m.checkSubscribers()
	m.resolver = resolver
	m.publishChange(subscribers)
}
