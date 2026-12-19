// Package keymap maps terminal keystrokes to named actions.
//
// Matching does not mutate a [Map]. Sequence progress lives in [Matcher], so a map
// can be shared by independent readers without sharing their partially typed
// sequences, provided its bindings are not changed concurrently.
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

// Action identifies an operation independently of the keystrokes bound to it.
// Empty is reserved for no action.
type Action string

func (a Action) String() string { return string(a) }

// requireAction refuses the empty action, which names no operation and so cannot
// be the target of a binding.
func requireAction(action Action) {
	if action == "" {
		panic("keymap: empty action")
	}
}

const DefaultTimeout = time.Second

// Resolver schedules resolve after wait and returns a function that cancels it.
//
// It expires incomplete prefixes and settles ambiguous ones. A one-shot
// scheduler on the event owner has this shape. Keymap neither
// imports that owner nor owns a clock. Resolve must run on the same goroutine that
// calls [Matcher.Handle]. Calling it after cancellation is harmless.
type Resolver func(wait time.Duration, resolve func()) (cancel func())

// Binding associates a chord sequence with an action. Values returned by
// [Map.Bindings] are caller-owned snapshots, so an application may sort, present or
// serialize them without changing the map.
type Binding struct {
	Keys   input.Keys
	Action Action
}

func (b Binding) String() string { return b.Keys.String() + " " + b.Action.String() }

// Own the validated sequence before admission calls out to consumers.
func newBinding(action Action, keys input.Keys) Binding {
	for _, chord := range keys {
		if err := chord.Validate(); err != nil {
			panic(err)
		}
	}
	return Binding{Keys: slices.Clone(keys), Action: Action(strings.Clone(action.String()))}
}

// Map associates chord sequences with actions.
//
// The zero value is an empty map. A nil *Map reads as empty. Binding and
// policy setters panic on a nil or busy map even for an unchanged request.
// A Map must not be copied after first use: a copy
// would share the binding store and lookup tree while rebuilding only one of them.
// Binding and policy changes require every consumer's Check to succeed before
// commit; a refusal panics with that error. All consumers Publish the committed
// state before any Changed notification runs. Mutating or subscribing during
// checks panics with ErrChecking; during publication it panics with ErrPublishing.
type Map struct {
	_ identity.NoCopy

	pressOnly       map[Action]bool
	sequenceTimeout time.Duration
	resolver        Resolver
	bound           []Binding
	root            trieNode
	version         *byte
	subscribers     weakset.Set[Subscription]
	phase           mapPhase
}

// Bind associates keys with action, replacing an existing binding for the same
// sequence. An empty sequence and a binding the map already holds change nothing,
// so they neither notify consumers nor abandon a pending sequence. An empty action,
// which is reserved for no action, and an invalid chord panic before any consumer
// checks or mutation.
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

// Rebind replaces every sequence bound to action with sequences, in one change, which
// is what applying a user's configured shortcuts means: the defaults it replaces stop
// working and the configured order becomes the order help reads. A sequence bound to
// another action moves to this one, as with [Map.Bind]. No sequences unbinds the
// action; empty sequences are ignored. An empty action and an invalid chord panic
// before any consumer checks or mutation. A result equal to the current bindings
// changes nothing.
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

// KeysAfter returns the bindings for action that can reach m when earlier
// maps consume matched keys, including prefixes of longer sequences.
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

// Bindings returns a deep copy of every binding, in binding order. It is the
// complete observation surface for applications that present or persist a key map;
// use [Map.Keys] when only one action is relevant.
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

// Continuations returns copies of the bindings that a typed prefix can still complete,
// in binding order, so an interface can show what may follow a partial sequence such
// as [Matcher.Keys]. Each binding keeps its complete sequence; the prefix itself is
// not a continuation even when it names an action of its own.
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

// ActionFor resolves a single press or repeat using the same layout-aware
// precedence as Matcher.Handle. It never consumes a sequence prefix.
func (m *Map) ActionFor(key input.Key) (Action, bool) {
	if !key.Down() {
		return "", false
	}
	node, _ := m.matchKey(nil, key)
	action, matched := m.actionAt(node)
	if matched && m.suppresses(key, action) {
		return "", false
	}
	return action, matched
}

func (m *Map) suppresses(key input.Key, action Action) bool {
	return key.Transition == input.Repeat && m.pressOnly[action]
}

// SetPressOnly makes a repeated stroke consume its binding without running the
// action. A terminal must report repeat transitions to distinguish a held key.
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

// The trie indexes the ordered bindings. Appending preserves the existing slots;
// removing or reordering bindings reindexes the complete result before publication.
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

// SetTimeout invalidates pending sequences with the old timing policy. Nonpositive
// durations select DefaultTimeout, including for the zero Map.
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

// SetResolver replaces prefix scheduling and revokes old pending sequences.
// Nil waits for a further key to settle an exact prefix.
func (m *Map) SetResolver(resolver Resolver) {
	m.requireIdle()
	if m.resolver == nil && resolver == nil {
		return
	}
	subscribers := m.checkSubscribers()
	m.resolver = resolver
	m.publishChange(subscribers)
}
