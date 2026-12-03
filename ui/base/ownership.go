package base

import (
	"slices"

	"github.com/Tangerg/oolong/ui/internal/retention"
)

// noCopy is the standard go vet marker for mutable owners whose internal references
// make copying after first use unsafe. Its methods are never called.
type noCopy struct{}

func (*noCopy) Lock()   {}
func (*noCopy) Unlock() {}

// own replaces dst with a copy of src while keeping spare storage proportional to
// the live collection. Ordinary refreshes reuse their allocation; a collection that
// shrinks far below an old peak releases that peak instead of retaining it for the
// lifetime of a streaming interface.
func own[T any](dst, src []T) []T {
	if len(src) == 0 {
		return nil
	}
	if cap(dst) < len(src) || retention.ShouldCompact(cap(dst), len(src)) {
		return slices.Clone(src)
	}
	owned := dst[:len(src)]
	copy(owned, src)
	if len(dst) > len(owned) {
		clear(dst[len(owned):])
	}
	return owned
}
