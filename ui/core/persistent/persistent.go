// Package persistent keeps growing content as immutable sequences. A revision
// shares the storage of every value it keeps, so it costs about what changed
// instead of the length of the whole document.
package persistent

import (
	"iter"
	"slices"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Smaller chunks copy fewer tail values but grow the index more often.
// This size balances streamed replies and megabyte documents.
const chunkSize = 32

// Sequence is an immutable run of values. Copies share storage and can be read
// concurrently. Its zero value is empty. Values that hold pointers or slices
// are shared too, so treat what they refer to as immutable.
type Sequence[T any] struct {
	// Allocate chunks separately: sharing a small prefix must not
	// pin discarded values in the same array.
	full []*[chunkSize]T
	last []T
}

// Len returns the number of values.
func (s Sequence[T]) Len() int { return len(s.full)*chunkSize + len(s.last) }

// At returns the value at index, which must be in range.
func (s Sequence[T]) At(index int) T {
	if chunk := index / chunkSize; chunk < len(s.full) {
		return s.full[chunk][index%chunkSize]
	}
	return s.last[index-len(s.full)*chunkSize]
}

// From yields the values from first on, with their indexes. A first at or past
// the end yields nothing.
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

// Shared returns how many leading values s and other certainly have in common,
// because both hold the same storage. It compares no values: a value that a
// builder copied into its first incomplete chunk is not counted.
func (s Sequence[T]) Shared(other Sequence[T]) int {
	n := 0
	for n < min(len(s.full), len(other.full)) && s.full[n] == other.full[n] {
		n++
	}
	return n * chunkSize
}

// Keep starts a builder from the first count values, which must be in range.
// The builder shares their complete chunks and nothing after them.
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

// Builder appends to a sequence. It has one owner: two copies would write their
// next values into the same storage. Its zero value is empty and ready.
// A Builder must not be copied after first use.
type Builder[T any] struct {
	_      identity.NoCopy
	values Sequence[T]
}

// Len returns the number of values appended or kept so far.
func (b *Builder[T]) Len() int { return b.values.Len() }

// Append adds values at the end. Sequences taken earlier do not change.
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

// Sequence returns the values so far without copying them. The builder may
// continue; it only ever writes past the end of the returned sequence.
func (b *Builder[T]) Sequence() Sequence[T] {
	return Sequence[T]{full: slices.Clip(b.values.full), last: slices.Clip(b.values.last)}
}
