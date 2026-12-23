package persistent_test

import (
	"runtime"
	"slices"
	"sync"
	"testing"
	"weak"

	"github.com/Tangerg/oolong/ui/core/persistent"
)

// Large enough to cross several chunks and end inside one.
const size = 101

func numbers(from, count int) []int {
	values := make([]int, count)
	for i := range values {
		values[i] = from + i
	}
	return values
}

func sequence[T any](values ...T) persistent.Sequence[T] {
	var b persistent.Builder[T]
	b.Append(values...)
	return b.Sequence()
}

func collect[T any](s persistent.Sequence[T], first int) []T {
	var values []T
	for index, value := range s.From(first) {
		if index != first+len(values) {
			panic("sequence yielded an index out of order")
		}
		values = append(values, value)
	}
	return values
}

// Whichever chunk a kept prefix ends in, growing it leaves the original as it
// was, even while the original is being read.
func TestKeptPrefixesGrowWithoutChangingTheirSource(t *testing.T) {
	want := numbers(0, size)
	original := sequence(want...)
	suffix := numbers(1000, size)
	for count := range size + 1 {
		var readers sync.WaitGroup
		readers.Go(func() {
			if got := collect(original, 0); !slices.Equal(got, want) {
				t.Errorf("source read %v while a prefix grew", got)
			}
		})
		grown := original.Keep(count)
		grown.Append(suffix[:40]...)
		for _, value := range suffix[40:] {
			grown.Append(value)
		}
		readers.Wait()
		got, expected := grown.Sequence(), slices.Concat(want[:count], suffix)
		if got.Len() != len(expected) || grown.Len() != got.Len() || !slices.Equal(collect(got, 0), expected) || got.At(count) != suffix[0] {
			t.Fatalf("Keep(%d) grew to %v", count, collect(got, 0))
		}
		if tail := collect(got, count); !slices.Equal(tail, suffix) {
			t.Fatalf("From(%d) yielded %v", count, tail)
		}
	}
	if !slices.Equal(collect(original, 0), want) {
		t.Fatal("growing a prefix changed its source")
	}
}

func TestSequenceDoesNotFollowItsBuilder(t *testing.T) {
	var b persistent.Builder[int]
	var taken []persistent.Sequence[int]
	for i := range size {
		taken = append(taken, b.Sequence())
		b.Append(i)
	}
	for count, s := range taken {
		if got := collect(s, 0); s.Len() != count || !slices.Equal(got, numbers(0, count)) {
			t.Fatalf("sequence of %d values became %v", count, got)
		}
	}
}

func TestSharedCountsOnlyStorageHeldInCommon(t *testing.T) {
	original := sequence(numbers(0, size)...)
	if n := original.Shared(sequence(numbers(0, size)...)); n != 0 {
		t.Fatalf("separate sequences with equal values share %d", n)
	}
	for count := range size + 1 {
		grown := original.Keep(count)
		grown.Append(numbers(1000, size)...)
		next := grown.Sequence()
		// Only one incomplete chunk may be copied, however long the prefix is.
		if n := original.Shared(next); n > count || count-n > 31 || n != next.Shared(original) {
			t.Fatalf("sharing %d of %d kept values", n, count)
		}
	}
}

func TestReadingFromTheEndYieldsNothing(t *testing.T) {
	for _, count := range []int{0, 5, 32, 64, size} {
		s := sequence(numbers(0, count)...)
		if got := collect(s, count); len(got) != 0 {
			t.Fatalf("From(%d) of %d values yielded %v", count, count, got)
		}
	}
}

func TestKeptPrefixReleasesDiscardedValues(t *testing.T) {
	// The runtime packs small pointer-free values into one allocation, where a kept
	// neighbour would hold a discarded one. This is too large to be packed.
	type value [4]int
	kept, discarded := func() (persistent.Sequence[*value], weak.Pointer[value]) {
		var b persistent.Builder[*value]
		for i := range size {
			b.Append(&value{i})
		}
		s := b.Sequence()
		prefix := s.Keep(33)
		return prefix.Sequence(), weak.Make(s.At(33))
	}()
	runtime.GC()
	if discarded.Value() != nil {
		t.Fatal("a kept prefix holds the first value after it")
	}
	if got := kept.At(32)[0]; got != 32 {
		t.Fatalf("last kept value = %d", got)
	}
}
