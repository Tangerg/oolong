// Package persistent provides immutable sequences that share storage, so that a revision
// costs what it changed.
package persistent

import (
	"iter"
	"slices"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Smaller chunks copy fewer values and grow the index more often. This size balances
// streamed replies and megabyte documents.
const chunkSize = 32

// Sequence is an immutable run of values that can be read concurrently. The zero value is
// empty. What its values point to is shared as well and must not change.
type Sequence[T any] struct {
	// Each chunk is an allocation of its own, so a shared prefix does not keep the rest
	// alive.
	full []*[chunkSize]T
	last []T
}

func (s Sequence[T]) Len() int { return len(s.full)*chunkSize + len(s.last) }

func (s Sequence[T]) At(index int) T {
	if chunk := index / chunkSize; chunk < len(s.full) {
		return s.full[chunk][index%chunkSize]
	}
	return s.last[index-len(s.full)*chunkSize]
}

// From yields the values from first on with their indexes, and nothing past the end.
func (s Sequence[T]) From(first int) iter.Seq2[int, T] {
	return func(yield func(int, T) bool) {
		index := first
		for chunk := first / chunkSize; chunk <= len(s.full); chunk++ {
			values := s.last
			if chunk < len(s.full) {
				values = s.full[chunk][:]
			}
			for offset := index % chunkSize; offset < len(values); offset++ {
				if !yield(index, values[offset]) {
					return
				}
				index++
			}
		}
	}
}

// Shared returns how many leading values both sequences take from the same storage. It
// compares no values, so it can miss equal ones.
func (s Sequence[T]) Shared(other Sequence[T]) int {
	n := 0
	for n < min(len(s.full), len(other.full)) && s.full[n] == other.full[n] {
		n++
	}
	return n * chunkSize
}

// Keep starts a builder with the first count values, sharing their complete chunks.
func (s Sequence[T]) Keep(count int) *Builder[T] {
	chunks := count / chunkSize
	full := s.full
	if chunks < len(full) {
		full = slices.Clone(full[:chunks])
	}
	kept := &Builder[T]{values: Sequence[T]{full: slices.Clip(full)}}
	if rest := count % chunkSize; rest > 0 {
		partial := s.last
		if chunks < len(s.full) {
			partial = s.full[chunks][:]
		}
		// A tight clone would copy the tail again on the first append.
		kept.values.last = make([]T, rest, min(chunkSize, rest*2))
		copy(kept.values.last, partial[:rest])
	}
	return kept
}

// Builder appends to a sequence. The zero value is empty and ready. A Builder must not be
// copied after first use, or both copies write to the same storage.
type Builder[T any] struct {
	_      identity.NoCopy
	values Sequence[T]
}

func (b *Builder[T]) Len() int { return b.values.Len() }

// Append does not change sequences taken earlier.
func (b *Builder[T]) Append(values ...T) {
	s := &b.values
	for len(values) > 0 {
		if s.last == nil && len(s.full) > 0 {
			s.last = make([]T, 0, chunkSize)
		}
		room := min(len(values), chunkSize-len(s.last))
		s.last = append(s.last, values[:room]...)
		values = values[room:]
		if len(s.last) == chunkSize {
			s.full = append(s.full, (*[chunkSize]T)(s.last))
			s.last = nil
		}
	}
}

// Sequence returns the values so far without copying them. The builder may continue.
func (b *Builder[T]) Sequence() Sequence[T] {
	return Sequence[T]{full: slices.Clip(b.values.full), last: slices.Clip(b.values.last)}
}
