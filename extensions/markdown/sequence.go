package markdown

import (
	"iter"
	"slices"
)

// sequenceChunk bounds how many values a prefix needs to copy.
const sequenceChunk = 64

// Only the builder can append, before publishing. A prefix shares full
// chunks but owns the partial one, so old snapshots stay readable.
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
	return sequence[T]{spare: make([]T, n), full: make([][]T, 0, n/sequenceChunk)}
}

// A short list item can start with ordinary append growth. Only builders
// that already filled a chunk reserve a whole one when the estimate runs out.
func (s *sequence[T]) next() {
	switch {
	case len(s.spare) > 0:
		size := min(len(s.spare), sequenceChunk)
		s.last, s.spare = s.spare[:0:size], s.spare[size:]
	case len(s.full) > 0:
		s.last = make([]T, 0, sequenceChunk)
	}
}

func (s *sequence[T]) push(values ...T) {
	for len(values) > 0 {
		if s.last == nil {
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

func (s *sequence[T]) prefix(n int) sequence[T] {
	var shared sequence[T]
	chunks := n / sequenceChunk
	if chunks > 0 {
		// The first new full chunk must not overwrite the original index.
		shared.full = slices.Clip(s.full[:chunks])
	}
	if rest := n % sequenceChunk; rest > 0 {
		partial := s.last
		if chunks < len(s.full) {
			partial = s.full[chunks]
		}
		// A tight clone would copy the tail again on the first append.
		shared.last = make([]T, rest, min(sequenceChunk, rest*2))
		copy(shared.last, partial[:rest])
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
