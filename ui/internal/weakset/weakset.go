// Package weakset owns registrations that do not keep their members alive, so a
// long-lived owner can notify short-lived consumers without retaining them.
package weakset

import (
	"iter"
	"weak"

	"github.com/Tangerg/oolong/ui/internal/retention"
)

// Set is a registry of weakly held members in registration order. The zero value
// is empty. A Set belongs to its owner's goroutine.
type Set[T any] struct{ members []weak.Pointer[T] }

// Add registers member. A full registry first drops collected members, so its
// storage follows the live set rather than every member it ever held.
func (s *Set[T]) Add(member *T) {
	if len(s.members) == cap(s.members) {
		s.Prune(nil)
	}
	s.members = append(s.members, weak.Make(member))
}

// All visits live members in registration order without retaining a snapshot.
// Use Live instead if visiting a member can change the set.
func (s *Set[T]) All() iter.Seq[*T] {
	return func(yield func(*T) bool) {
		for _, reference := range s.members {
			if member := reference.Value(); member != nil && !yield(member) {
				return
			}
		}
	}
}

// Prune drops collected members and, when keep is not nil, the live members keep
// refuses, releasing storage a past peak left behind.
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

// Live prunes collected registrations and returns a strong snapshot in
// registration order. Callbacks can change membership during delivery.
func (s *Set[T]) Live() []*T {
	var live []*T
	s.Prune(func(member *T) bool {
		live = append(live, member)
		return true
	})
	return live
}
