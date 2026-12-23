package base

import (
	"context"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Lookup asks a question whose answer may take a while and hears only the answer to
// the latest one. A newer question, or [Lookup.Stop], ends the one before it, so an
// answer that arrives too late has nothing left to change.
//
// A Lookup belongs to the UI owner sequence. A nil Lookup is never waiting. Construct
// it with [NewLookup]. A Lookup must not be copied after first use.
type Lookup[Q, R any] struct {
	_        identity.NoCopy
	source   func(ctx context.Context, query Q, deliver func(R))
	answered func(query Q, answer R)
	waiting  *lookupRequest[Q]
}

// lookupRequest is one question still waiting. Its identity tells its own answer from
// that of an equal question asked earlier.
type lookupRequest[Q any] struct {
	query Q
	end   context.CancelFunc
}

type LookupConfig[Q, R any] struct {
	// Source starts finding the answer and returns without waiting for it. It calls
	// deliver on the UI owner, before returning or later. Only the first call counts,
	// and none does once ctx has ended, which is when the question is no longer the
	// latest or has its answer. Work done elsewhere watches ctx, for example as the
	// Context of a program scope.
	Source func(ctx context.Context, query Q, deliver func(answer R))
	// Answered receives each accepted answer. The lookup has stopped waiting by then,
	// so asking something else from here is allowed.
	Answered func(query Q, answer R)
}

// NewLookup panics without a Source or Answered.
func NewLookup[Q, R any](config LookupConfig[Q, R]) *Lookup[Q, R] {
	if config.Source == nil || config.Answered == nil {
		panic("base: a lookup needs Source and Answered")
	}
	return &Lookup[Q, R]{source: config.Source, answered: config.Answered}
}

// Ask replaces the question waiting for an answer, and reports whether this one still
// is when Source returns. It is not when Source delivered before returning, or led to
// a newer question. A Source that does not return leaves nothing waiting.
func (l *Lookup[Q, R]) Ask(query Q) (waiting bool) {
	l.Stop()
	ctx, end := context.WithCancel(context.Background()) //nolint:gosec // G118: settle calls end once the question is over.
	asked := &lookupRequest[Q]{query: query, end: end}
	l.waiting = asked
	returned := false
	defer func() {
		if !returned {
			l.settle(asked)
		}
	}()
	l.source(ctx, query, func(answer R) {
		if l.settle(asked) {
			l.answered(query, answer)
		}
	})
	returned = true
	return l.waiting == asked
}

// Pending returns the question waiting for its answer, and whether there is one.
func (l *Lookup[Q, R]) Pending() (query Q, waiting bool) {
	if l == nil || l.waiting == nil {
		return query, false
	}
	return l.waiting.query, true
}

// Stop gives up on the question waiting for its answer.
func (l *Lookup[Q, R]) Stop() {
	if l != nil && l.waiting != nil {
		l.settle(l.waiting)
	}
}

// settle ends a question and reports whether it was still the latest.
func (l *Lookup[Q, R]) settle(asked *lookupRequest[Q]) bool {
	if l.waiting != asked {
		return false
	}
	l.waiting = nil
	asked.end()
	return true
}
