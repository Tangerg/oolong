package base

import (
	"slices"

	"github.com/Tangerg/oolong/ui/internal/retention"
)

// own copies src into dst if its capacity fits, and otherwise allocates, so that a
// collection that has shrunk does not keep the memory of its peak.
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
