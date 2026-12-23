package base

import (
	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/internal/fifo"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// History keeps a limited number of values and lets a user walk back through them and forward
// to the draft. The zero value assigns values and keeps duplicates; [NewHistory] can change
// both. If a callback panics, nothing has changed. A History must not be copied after first
// use or used concurrently.
type History[T any] struct {
	_ identity.NoCopy

	entries fifo.Queue[T]
	// at counts back from the draft, which is zero. After a lower limit it can be one past the
	// oldest entry, so that Forward returns that one first.
	at    int
	draft T
	limit int
	clone func(T) T
	equal func(T, T) bool
}

type HistoryConfig[T any] struct {
	// Limit is how many entries to keep. Zero uses [DefaultHistoryLimit], and a negative limit
	// panics.
	Limit int
	// Clone returns a deep copy and must be pure. It is used for every value that is stored or
	// returned. Nil assigns, which is enough for immutable values.
	Clone func(T) T
	// Equal makes Add skip a value that equals the last one. It must be pure. Nil keeps every
	// value. [Equal] suits comparable types.
	Equal func(T, T) bool
}

// Equal suits [HistoryConfig] for comparable types.
func Equal[T comparable](a, b T) bool { return a == b }

// NewHistory panics for a negative limit.
func NewHistory[T any](config HistoryConfig[T]) *History[T] {
	h := &History[T]{clone: config.Clone, equal: config.Equal}
	h.SetLimit(config.Limit)
	return h
}

const DefaultHistoryLimit = 1000

// SetLimit drops the oldest entries beyond n. Zero restores [DefaultHistoryLimit], and a
// negative limit panics. If the current entry is dropped, Forward goes on with the oldest one
// left.
func (h *History[T]) SetLimit(n int) {
	requireNonNegative("history limit", n)
	h.limit = n
	h.trim()
}

// Limit returns the limit in effect.
func (h *History[T]) Limit() int {
	if h.limit == 0 {
		return DefaultHistoryLimit
	}
	return h.limit
}

// Add ends a walk and stores a copy of value, unless Equal matches the newest entry.
func (h *History[T]) Add(value T) {
	duplicate := h.Len() > 0 && h.equal != nil && h.equal(h.entries.At(h.Len()-1), value)
	if !duplicate {
		value = h.snapshot(value)
	}
	var zero T
	h.at, h.draft = 0, zero
	if duplicate {
		return
	}
	h.entries.Push(value)
	h.trim()
}

func (h *History[T]) snapshot(value T) T {
	if h.clone != nil {
		return h.clone(value)
	}
	return value
}

func (h *History[T]) trim() {
	limit := h.Limit()
	if h.Len() > limit {
		h.entries.Discard(h.Len() - limit)
		if h.at > h.Len() {
			h.at = h.Len() + 1
		}
	}
}

func (h *History[T]) Len() int { return h.entries.Len() }

// At returns a copy of the entry n steps back. The newest is one.
func (h *History[T]) At(n int) (T, bool) {
	if n < 1 || n > h.Len() {
		var zero T
		return zero, false
	}
	return h.snapshot(h.entries.At(h.Len() - n)), true
}

// Walking reports whether [History.Back] has left the draft.
func (h *History[T]) Walking() bool { return h.at > 0 }

// Back returns a copy of the next older entry, or false at the oldest. The first step keeps
// current as the draft.
func (h *History[T]) Back(current T) (T, bool) {
	if h.at >= h.Len() {
		var zero T
		return zero, false
	}
	draft := h.draft
	if h.at == 0 {
		draft = h.snapshot(current)
	}
	at := h.at + 1
	value, ok := h.At(at)
	h.at, h.draft = at, draft
	return value, ok
}

// Forward returns a copy of the next newer entry, or after the newest the draft, which ends
// the walk. Without a walk it returns false.
func (h *History[T]) Forward() (T, bool) {
	if h.at == 0 {
		var zero T
		return zero, false
	}
	at := h.at - 1
	if at == 0 {
		var zero T
		draft := h.draft
		h.at, h.draft = 0, zero
		return draft, true
	}
	value, ok := h.At(at)
	h.at = at
	return value, ok
}

// Cancel ends a walk and returns the draft. Without a walk it returns false.
func (h *History[T]) Cancel() (T, bool) {
	if h.at == 0 {
		var zero T
		return zero, false
	}
	h.at = 0
	var zero T
	draft := h.draft
	h.draft = zero
	return draft, true
}

// Recall returns copies of the entries that match query, the newest first, and does not
// affect a walk. text returns what to search in an entry and must not change it. An empty
// query returns every entry and needs no text.
func (h *History[T]) Recall(query string, text func(T) string) []Recalled[T] {
	if query != "" && text == nil {
		return nil
	}
	matcher := fuzzy.NewMatcher(query)
	out := []Recalled[T]{}
	if query == "" {
		out = make([]Recalled[T], 0, h.Len())
	}
	for step := 1; step <= h.Len(); step++ {
		entry := h.entries.At(h.Len() - step)
		var match fuzzy.Match
		if query != "" {
			var ok bool
			match, ok = matcher.Score(text(entry))
			if !ok {
				continue
			}
		}
		out = append(out, Recalled[T]{Entry: h.snapshot(entry), Step: step, At: match.At})
	}
	return out
}

type Recalled[T any] struct {
	Entry T
	// Step is the argument for [History.At].
	Step int
	// At holds the byte offsets of the match in the searched text.
	At []int
}

// HistoryCursor walks through a caller's entries, oldest first, and back to a draft, which can
// have another type. Copies move independently.
type HistoryCursor[T, D any] struct {
	entries []T
	draft   D
	offset  int
}

// BrowseHistory starts at the draft. entries must not change while the cursor is in use.
func BrowseHistory[T, D any](entries []T, draft D) HistoryCursor[T, D] {
	return HistoryCursor[T, D]{entries: entries, draft: draft}
}

// Position returns how many entries the cursor is back from the draft, and how many there are.
func (c HistoryCursor[T, D]) Position() (offset, total int) { return c.offset, len(c.entries) }

func (c HistoryCursor[T, D]) Draft() D { return c.draft }

// Back moves to the next older entry, or returns false at the oldest.
func (c *HistoryCursor[T, D]) Back() (T, bool) {
	if c.offset >= len(c.entries) {
		var zero T
		return zero, false
	}
	c.offset++
	return c.entries[len(c.entries)-c.offset], true
}

// Forward moves to the next newer entry, or returns false at the draft.
func (c *HistoryCursor[T, D]) Forward() (T, bool) {
	if c.offset > 0 {
		c.offset--
	}
	if c.offset == 0 {
		var zero T
		return zero, false
	}
	return c.entries[len(c.entries)-c.offset], true
}
