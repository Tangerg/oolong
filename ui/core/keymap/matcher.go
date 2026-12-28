package keymap

import (
	"slices"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Matcher follows a sequence through a [Map] and runs the action it completes. The zero
// value is ready. A Matcher belongs to one goroutine and must not be copied after first
// use. Changing the bindings or using another map drops the pending sequence.
type Matcher struct {
	_ identity.NoCopy

	pending *sequence
	ticket  *sequenceTicket
}

// sequenceTicket is replaced when a sequence is dropped, which makes its resolver inert.
type sequenceTicket struct{ _ byte }

type sequence struct {
	bindings *Map
	version  *mapVersion
	keys     input.Keys
	at       time.Time
	current  func() bool
	// exact is the action the keys already name.
	exact  Action
	do     func(Action) bool
	cancel func()
}

// Keys returns the chords of a pending sequence that can still continue.
func (m *Matcher) Keys() input.Keys {
	if p := m.pending; p == nil || p.bindings.version != p.version || !lifetimeCurrent(p.current) {
		return nil
	}
	return slices.Clone(m.pending.keys)
}

// Clear drops the pending sequence and cancels its resolver.
func (m *Matcher) Clear() {
	m.Reset(nil)
}

// Reset drops the pending sequence, runs change, and only then cancels the resolver, even
// if change panics. A cancellation that calls back therefore finds the change complete.
//
// It reports whether no other sequence or map took over meanwhile. If one did, the
// caller must stop handling the current input.
func (m *Matcher) Reset(change func()) (current bool) {
	var bindings *Map
	var version *mapVersion
	if m.pending != nil {
		bindings = m.pending.bindings
		version = bindings.version
	}
	cancel := m.abandon()
	ticket := m.ticket
	defer func() {
		if cancel != nil {
			cancel()
		}
		current = m.ticket == ticket && (bindings == nil || bindings.version == version)
	}()
	if change != nil {
		change()
	}
	return true
}

// ResetStale is Reset if the map changed since the sequence began. Otherwise it only
// runs change.
func (m *Matcher) ResetStale(change func()) {
	if m.pending != nil && m.pending.version != m.pending.bindings.version {
		m.Reset(change)
		return
	}
	if change != nil {
		change()
	}
}

func (m *Matcher) abandon() func() {
	var cancel func()
	if m.pending != nil {
		cancel = m.pending.cancel
	}
	m.pending = nil
	m.ticket = new(sequenceTicket)
	return cancel
}

// Handle continues the pending sequence with key or begins one, and passes a completed
// action to do.
//
// matched reports whether key belongs to a binding. handled is the answer of do for a
// binding of one chord. Every key of a longer sequence is handled, whatever do answers,
// because the user typed it as part of the sequence. A nil Map or do handles nothing.
//
// current reports whether the focus that received this input still holds. Once false it
// must stay false, and the sequence neither continues nor runs. Nil means that it always
// holds.
//
// A key that does not continue the sequence settles it and is then matched on its own,
// unless settling it dropped the matcher's state or changed the map.
func (m *Matcher) Handle(bindings *Map, key input.Key, current func() bool, do func(Action) bool) (matched, handled bool) {
	if m.Continue(bindings, key, current, do) {
		return true, true
	}
	if !key.Down() || bindings == nil || do == nil {
		return false, false
	}
	if !lifetimeCurrent(current) {
		return true, true
	}
	node, chord := bindings.matchKey(nil, key)
	if node == nil {
		return false, false
	}
	return true, m.take(sequence{bindings: bindings, keys: input.Keys{chord}, current: current, do: do}, node, key)
}

// Continue gives key to the pending sequence and reports whether that used it. A key
// that does not continue the sequence settles it and is free for other input.
//
// A composition calls Continue before the input it surrounds and Handle after it, so
// that input cannot take the later keys of a sequence. The parameters are those of
// [Matcher.Handle].
func (m *Matcher) Continue(bindings *Map, key input.Key, current func() bool, do func(Action) bool) bool {
	switch p := m.pending; {
	case p == nil || !key.Down():
		return false
	case do == nil || p.bindings != bindings || p.version != bindings.version || !lifetimeCurrent(p.current):
		// The bindings or the focus of the sequence are gone.
		return !m.Reset(nil)
	case !lifetimeCurrent(current):
		m.Clear()
		return true
	case m.expired(bindings.Timeout(), key.At):
		return m.resolveExact()
	}
	prefix := m.pending.keys
	node, chord := bindings.matchKey(prefix, key)
	if node == nil {
		// No longer binding can follow.
		return m.resolveExact()
	}
	m.take(sequence{bindings: bindings, keys: append(prefix, chord), current: current, do: do}, node, key)
	return true
}

// take runs the action at node, or keeps next pending if its keys can continue. key is the
// last of them.
func (m *Matcher) take(next sequence, node *trieNode, key input.Key) (handled bool) {
	next.exact, _ = next.bindings.actionAt(node)
	if next.bindings.suppresses(key, next.exact) || !m.Reset(nil) || !lifetimeCurrent(next.current) {
		return true
	}
	if len(node.next) == 0 {
		return next.do(next.exact)
	}
	next.version, next.at = next.bindings.version, key.At
	m.pend(next)
	return true
}

func lifetimeCurrent(current func() bool) bool { return current == nil || current() }

// expired reports whether timed input came too late to continue. A chord exactly at the
// timeout is in time, and one without an arrival time always is.
func (m *Matcher) expired(timeout time.Duration, now time.Time) bool {
	if m.pending == nil || m.pending.at.IsZero() || now.IsZero() {
		return false
	}
	elapsed := now.Sub(m.pending.at)
	return elapsed < 0 || elapsed > timeout
}

// pend keeps next until its resolver ends it. A prefix without an action expires too, or
// hints about it would stay.
func (m *Matcher) pend(next sequence) {
	m.pending = &next
	bindings := next.bindings
	if bindings.resolver == nil {
		return
	}
	ticket := m.ticket
	returned := false
	defer func() {
		// A scheduler may keep resolve and then panic. Revoke that dispatch, but not a newer
		// sequence that began meanwhile.
		if !returned && m.ticket == ticket {
			m.Clear()
		}
	}()
	cancel := bindings.resolver(bindings.Timeout(), func() { m.resolve(ticket) })
	returned = true
	if m.ticket == ticket && m.pending != nil {
		m.pending.cancel = cancel
	} else if cancel != nil {
		// The resolver may have resolved at once and still returned a cancellation.
		cancel()
	}
}

func (m *Matcher) resolve(ticket *sequenceTicket) {
	if m.ticket != ticket {
		return
	}
	m.resolveExact()
}

func (m *Matcher) resolveExact() bool {
	var action Action
	var do func(Action) bool
	var current func() bool
	var bindings *Map
	var version *mapVersion
	if p := m.pending; p != nil {
		action, current, bindings, version = p.exact, p.current, p.bindings, p.version
		if p.version == p.bindings.version {
			do = p.do
		}
	}
	if !m.Reset(nil) {
		return true
	}
	ticket := m.ticket
	if action != "" && do != nil && lifetimeCurrent(current) {
		do(action)
	}
	return m.ticket != ticket || bindings != nil && bindings.version != version || !lifetimeCurrent(current)
}
