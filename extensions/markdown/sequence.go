package markdown

import (
	"iter"
	"slices"
)

// Smaller chunks copy fewer tail values but grow the index more often.
// This size balances streamed replies and megabyte documents.
const sequenceChunk = 32

// Once published, a full chunk is immutable. Allocate chunks separately:
// sharing a small prefix must not pin discarded rows in the same array.
type sequence[T any] struct {
	full []*[sequenceChunk]T
	last []T
}

func sequenceFor[T any](n int) sequence[T] {
	return sequence[T]{
		full: make([]*[sequenceChunk]T, 0, n/sequenceChunk),
		last: make([]T, 0, min(n, sequenceChunk)),
	}
}

func (s *sequence[T]) push(values ...T) {
	for len(values) > 0 {
		if s.last == nil && len(s.full) > 0 {
			s.last = make([]T, 0, sequenceChunk)
		}
		room := min(len(values), sequenceChunk-len(s.last))
		s.last = append(s.last, values[:room]...)
		values = values[room:]
		if len(s.last) == sequenceChunk {
			s.full = append(s.full, (*[sequenceChunk]T)(s.last))
			s.last = nil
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
	if chunks == len(s.full) {
		// Appending to a shared index must allocate a new one.
		shared.full = slices.Clip(s.full)
	} else {
		// The old index can otherwise keep the removed chunks alive.
		shared.full = slices.Clone(s.full[:chunks])
	}
	if rest := n % sequenceChunk; rest > 0 {
		partial := s.last
		if chunks < len(s.full) {
			partial = s.full[chunks][:]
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
				values = s.full[chunk][:]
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
		values = append(values, chunk[:]...)
	}
	return append(values, s.last...)
}
