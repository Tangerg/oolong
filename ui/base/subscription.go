package base

import (
	"slices"

	"github.com/Tangerg/oolong/ui/internal/fifo"
)

// subscriptions delivers each change to the callbacks present at that moment. One that is
// removed meanwhile is not called.
type (
	subscription[T any] struct{ callback func(T) }
	notice[T any]       struct {
		receiver *subscription[T]
		value    T
	}
	subscriptions[T any] struct {
		entries    []*subscription[T]
		pending    fifo.Queue[notice[T]]
		publishing bool
	}
)

func (s *subscriptions[T]) add(callback func(T)) func() {
	if callback == nil {
		panic("base: nil subscription")
	}
	entry := &subscription[T]{callback: callback}
	s.entries = append(s.entries, entry)
	return func() {
		if entry.callback == nil {
			return
		}
		entry.callback = nil
		if index := slices.Index(s.entries, entry); index >= 0 {
			s.entries = slices.Delete(s.entries, index, index+1)
		}
	}
}

// publish fixes the receivers before wake, which can run application code that subscribes.
func (s *subscriptions[T]) publish(value T, wake func()) {
	for _, entry := range s.entries {
		s.pending.Push(notice[T]{entry, value})
	}
	if s.publishing {
		wake()
		return
	}
	s.publishing = true
	defer func() { s.publishing = false }()
	defer s.drain()
	wake()
}

func (s *subscriptions[T]) drain() {
	// Only a panic in a callback leaves notices behind. Deliver them while it unwinds.
	defer func() {
		if s.pending.Len() != 0 {
			s.drain()
		}
	}()
	for {
		next, ok := s.pending.Pop()
		if !ok {
			return
		}
		if fn := next.receiver.callback; fn != nil {
			fn(next.value)
		}
	}
}
