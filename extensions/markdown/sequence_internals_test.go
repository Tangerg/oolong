package markdown

import (
	"runtime"
	"slices"
	"sync"
	"testing"
	"weak"
)

// A sequence built on another's prefix must leave the other's values as they
// were, whichever array the prefix ends in, even while the other is being read.
func TestSequencePrefixesShareWithoutWritingIntoEachOther(t *testing.T) {
	const size = 3*sequenceChunk + 5
	var suffix [2 * sequenceChunk]int
	for i := range suffix {
		suffix[i] = -i - 1
	}
	for _, original := range []sequence[int]{{}, sequenceFor[int](size)} {
		for value := range size {
			original.push(value)
		}
		want := original.slice()
		for n := 0; n <= original.len(); n++ {
			var readers sync.WaitGroup
			readers.Go(func() {
				for index, value := range original.from(0) {
					if *value != want[index] {
						t.Errorf("original[%d] = %d while a prefix grew", index, *value)
					}
				}
			})
			grown := original.prefix(n)
			grown.push(suffix[:sequenceChunk+3]...)
			for _, value := range suffix[sequenceChunk+3:] {
				grown.push(value)
			}
			readers.Wait()
			expected := slices.Concat(want[:n], suffix[:])
			if got := grown.slice(); grown.len() != len(expected) || !slices.Equal(got, expected) || *grown.at(n) != suffix[0] {
				t.Fatalf("prefix(%d) grown to %v", n, got)
			}
		}
		if !slices.Equal(original.slice(), want) {
			t.Fatal("growing a prefix changed the original")
		}
	}
}

func TestSequencePrefixReleasesDiscardedChunks(t *testing.T) {
	const size = 4 * sequenceChunk
	kept, discarded := func() (sequence[int], weak.Pointer[int]) {
		values := sequenceFor[int](size)
		for i := range size {
			values.push(i)
		}
		return values.prefix(sequenceChunk + 1), weak.Make(values.at(size - 1))
	}()
	runtime.GC()
	if discarded.Value() != nil {
		t.Fatal("shared prefix retained an unrelated chunk")
	}
	if got := *kept.at(sequenceChunk); got != sequenceChunk {
		t.Fatalf("last retained value = %d", got)
	}
}
