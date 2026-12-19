// Package fifo provides an ownership-safe in-memory first-in, first-out queue for
// the UI's internal owners.
package fifo

import (
	"iter"
	"slices"

	"github.com/Tangerg/oolong/ui/internal/retention"
)

// Queue owns an ordered collection of values waiting to be taken.
//
// Removing values clears their slots immediately. After a burst recedes, Queue also
// keeps its backing storage proportional to the live suffix instead of retaining the
// largest historical backlog. The zero value is ready.
type Queue[T any] struct {
	items []T
	head  int
	reuse int
}

// Buffered retains cleared storage for repeated bursts up to size. Clear
// still releases all storage, and larger bursts shrink as usual.
func Buffered[T any](size int) Queue[T] {
	return Queue[T]{reuse: size}
}

func (q *Queue[T]) Len() int { return len(q.items) - q.head }

// Capacity includes removed slots still backed by the live allocation.
func (q *Queue[T]) Capacity() int { return cap(q.items) }

func (q *Queue[T]) At(index int) T { return q.items[q.head:][index] }

// Values visits the live sequence in order. The queue must not change during iteration.
func (q *Queue[T]) Values() iter.Seq[T] {
	return func(yield func(T) bool) { slices.Values(q.items[q.head:])(yield) }
}

func (q *Queue[T]) Push(values ...T) { q.items = append(q.items, values...) }

func (q *Queue[T]) Discard(count int) {
	if n := min(count, q.Len()); n > 0 {
		q.release(n)
	}
}

func (q *Queue[T]) Pop() (T, bool) {
	if q.Len() == 0 {
		var zero T
		return zero, false
	}
	value := q.items[q.head]
	q.release(1)
	return value, true
}

func (q *Queue[T]) Clear() {
	clear(q.items)
	q.items = nil
	q.head = 0
}

func (q *Queue[T]) release(n int) {
	clear(q.items[q.head : q.head+n])
	q.head += n
	live := q.Len()
	if live == 0 {
		if cap(q.items) > q.reuse {
			q.items = nil
		} else {
			q.items = q.items[:0]
		}
		q.head = 0
		return
	}
	if cap(q.items) > q.reuse && retention.ShouldCompact(cap(q.items), live) {
		items := make([]T, live, max(live, q.reuse))
		copy(items, q.items[q.head:])
		q.items = items
		q.head = 0
		return
	}
	if q.head < len(q.items)/2 {
		return
	}
	copy(q.items, q.items[q.head:])
	clear(q.items[live:])
	q.items = q.items[:live]
	q.head = 0
}
