package markdown

import (
	"slices"
	"sync"
	"testing"
)

// A sequence built on another's prefix must leave the other's values as they
// were, whichever array the prefix ends in, even while the other is being read.
func TestSequencePrefixesShareWithoutWritingIntoEachOther(t *testing.T) {
	var original sequence[int]
	for value := range 3*sequenceChunk + 5 {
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
		// Half pushed in bulk across array boundaries, half one by one.
		var bulk []int
		for value := range sequenceChunk + 3 {
			bulk = append(bulk, -1-value)
		}
		grown.pushAll(bulk)
		for value := sequenceChunk + 3; value < 2*sequenceChunk; value++ {
			grown.push(-1 - value)
		}
		readers.Wait()
		if got := grown.slice(); !slices.Equal(got[:n], want[:n]) || grown.len() != n+2*sequenceChunk || *grown.at(n) != -1 {
			t.Fatalf("prefix(%d) grown to %v", n, got)
		}
	}
	if !slices.Equal(original.slice(), want) {
		t.Fatal("growing a prefix changed the original")
	}
}
