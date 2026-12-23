// Package weakset holds members without keeping them alive.
package weakset

import (
	"iter"
	"weak"

	"github.com/Tangerg/oolong/ui/internal/retention"
)

// Set holds members weakly, in the order they were added. The zero value is empty. A Set
// belongs to one goroutine.
type Set[T any] struct{ members []weak.Pointer[T] }

// Add drops collected members before the storage would grow.
func (s *Set[T]) Add(member *T) {
	if len(s.members) == cap(s.members) {
		s.Prune(nil)
	}
	s.members = append(s.members, weak.Make(member))
}

// All yields the live members in order. A visit must not change the set; [Set.Live] allows
// that.
func (s *Set[T]) All() iter.Seq[*T] {
	return func(yield func(*T) bool) {
		for _, reference := range s.members {
			if member := reference.Value(); member != nil && !yield(member) {
				return
			}
		}
	}
}

// Prune drops collected members and those that keep refuses. A nil keep refuses none.
func (s *Set[T]) Prune(keep func(*T) bool) {
	live := s.members[:0]
	for _, reference := range s.members {
		if member := reference.Value(); member != nil && (keep == nil || keep(member)) {
			live = append(live, reference)
		}
	}
	clear(s.members[len(live):])
	s.members = retention.Trim(live)
}

// Live returns the live members in order, as strong pointers. The set may change while the
// result is in use.
func (s *Set[T]) Live() []*T {
	var live []*T
	s.Prune(func(member *T) bool {
		live = append(live, member)
		return true
	})
	return live
}
