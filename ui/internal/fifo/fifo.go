// Package fifo provides an in-memory queue that does not hold on to removed values.
package fifo

import (
	"iter"
	"slices"

	"github.com/Tangerg/oolong/ui/internal/retention"
)

// Queue is a first-in, first-out queue. Its storage shrinks again after a burst. The zero
// value is ready to use.
type Queue[T any] struct {
	items []T
	head  int
	reuse int
}

// Buffered returns a queue that keeps storage for size values between bursts. Clear
// releases it all the same.
func Buffered[T any](size int) Queue[T] {
	return Queue[T]{reuse: size}
}

func (q *Queue[T]) Len() int { return len(q.items) - q.head }

// Capacity includes the slots of removed values that are still allocated.
func (q *Queue[T]) Capacity() int { return cap(q.items) }

func (q *Queue[T]) At(index int) T { return q.items[q.head:][index] }

// Values yields the queue in order. It must not change during the iteration.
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
