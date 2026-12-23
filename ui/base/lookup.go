package base

import (
	"context"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Lookup asks for something that may take a while and delivers only the answer to the
// latest question. A newer question or [Lookup.Stop] cancels the one before. Use it on the
// UI goroutine. A nil Lookup never waits. Create it with [NewLookup]. A Lookup must not be
// copied after first use.
type Lookup[Q, R any] struct {
	_        identity.NoCopy
	source   func(ctx context.Context, query Q, deliver func(R))
	answered func(query Q, answer R)
	waiting  *lookupRequest[Q]
}

// lookupRequest is compared by address, because the same question can be asked twice.
type lookupRequest[Q any] struct {
	query Q
	end   context.CancelFunc
}

type LookupConfig[Q, R any] struct {
	// Source starts to find the answer and returns without waiting. It calls deliver on the
	// UI goroutine, before returning or later. Only the first call counts, and none after
	// ctx is canceled, which happens once the question is answered or given up. Work that
	// Source starts should watch ctx.
	Source func(ctx context.Context, query Q, deliver func(answer R))
	// Answered gets the accepted answer. It may ask the next question.
	Answered func(query Q, answer R)
}

// NewLookup panics without Source or Answered.
func NewLookup[Q, R any](config LookupConfig[Q, R]) *Lookup[Q, R] {
	if config.Source == nil || config.Answered == nil {
		panic("base: a lookup needs Source and Answered")
	}
	return &Lookup[Q, R]{source: config.Source, answered: config.Answered}
}

// Ask gives up the current question for this one. It reports whether the answer is still
// awaited when Source returns, which is false if Source has already delivered it or a newer
// question was asked. If Source panics, nothing is awaited.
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

func (l *Lookup[Q, R]) Pending() (query Q, waiting bool) {
	if l == nil || l.waiting == nil {
		return query, false
	}
	return l.waiting.query, true
}

func (l *Lookup[Q, R]) Stop() {
	if l != nil && l.waiting != nil {
		l.settle(l.waiting)
	}
}

// settle reports whether asked was still the latest question.
func (l *Lookup[Q, R]) settle(asked *lookupRequest[Q]) bool {
	if l.waiting != asked {
		return false
	}
	l.waiting = nil
	asked.end()
	return true
}
