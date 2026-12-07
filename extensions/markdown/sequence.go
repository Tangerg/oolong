package markdown

import (
	"iter"
	"slices"
)

// sequenceChunk bounds what extending a sequence's prefix copies.
const sequenceChunk = 64

// sequence is an append-only list kept in arrays of sequenceChunk elements. A
// sequence built on another's prefix shares every full array and copies only
// the partial one, so a streamed document's blocks, places and rows grow by
// their tail rather than being copied whole on every revision.
//
// Only the sequence's builder pushes, and only before publishing it. A full
// array is never written again, and every partial array has one owner, so
// readers of a published sequence never race with one built on its prefix.
type sequence[T any] struct {
	full [][]T
	last []T
	// spare is room reserved by sequenceFor that later arrays are cut from.
	spare []T
}

// sequenceFor reserves room for the n values a builder knows it will push, in
// one allocation that its arrays are cut from. Each array is capped at its own
// end, so filling one never writes into the next.
func sequenceFor[T any](n int) sequence[T] {
	s := sequence[T]{spare: make([]T, n), full: make([][]T, 0, n/sequenceChunk)}
	s.next()
	return s
}

// next starts the partial array: cut from spare room when there is some, and
// otherwise left to grow as append does, so the many short sequences of list
// items do not each hold a whole chunk.
func (s *sequence[T]) next() {
	size := min(len(s.spare), sequenceChunk)
	s.last, s.spare = s.spare[:0:size], s.spare[size:]
	if size == 0 {
		s.last = nil
		if len(s.full) > 0 {
			s.last = make([]T, 0, sequenceChunk)
		}
	}
}

func (s *sequence[T]) push(value T) {
	if s.last == nil && len(s.full) > 0 {
		s.next()
	}
	s.last = append(s.last, value)
	if len(s.last) == sequenceChunk {
		s.full, s.last = append(s.full, s.last), nil
	}
}

// pushAll appends values a chunk at a time, as push would one by one.
func (s *sequence[T]) pushAll(values []T) {
	for len(values) > 0 {
		if s.last == nil && len(s.full) > 0 {
			s.next()
		}
		room := min(len(values), sequenceChunk-len(s.last))
		s.last = append(s.last, values[:room]...)
		values = values[room:]
		if len(s.last) == sequenceChunk {
			s.full, s.last = append(s.full, s.last), nil
		}
	}
}

func (s *sequence[T]) len() int { return len(s.full)*sequenceChunk + len(s.last) }

func (s *sequence[T]) at(index int) *T {
	if chunk := index / sequenceChunk; chunk < len(s.full) {
		return &s.full[chunk][index%sequenceChunk]
	}
	return &s.last[index%sequenceChunk]
}

// prefix returns the first n values as a sequence of their own: the full
// arrays are shared, and the partial one is copied for the new owner to extend.
func (s *sequence[T]) prefix(n int) sequence[T] {
	chunks := n / sequenceChunk
	// Clipped, so a push that completes an array copies the list of arrays
	// instead of writing past this prefix into one another sequence still uses.
	shared := sequence[T]{full: slices.Clip(s.full[:chunks])}
	if rest := n % sequenceChunk; rest > 0 {
		partial := s.last
		if chunks < len(s.full) {
			partial = s.full[chunks]
		}
		shared.last = slices.Clone(partial[:rest])
	}
	return shared
}

// from yields the values from index from on, with their indexes.
func (s *sequence[T]) from(from int) iter.Seq2[int, *T] {
	return func(yield func(int, *T) bool) {
		index := from
		for chunk := from / sequenceChunk; chunk <= len(s.full); chunk++ {
			values := s.last
			if chunk < len(s.full) {
				values = s.full[chunk]
			}
			for offset := index % sequenceChunk; offset < len(values); offset++ {
				if !yield(index, &values[offset]) {
					return
				}
				index++
			}
		}
	}
}

func (s *sequence[T]) slice() []T {
	values := make([]T, 0, s.len())
	for _, chunk := range s.full {
		values = append(values, chunk...)
	}
	return append(values, s.last...)
}
