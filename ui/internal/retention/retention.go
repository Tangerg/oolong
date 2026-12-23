// Package retention decides when a collection gives up storage left from a past peak.
package retention

import "slices"

// ShouldCompact reports whether capacity is much larger than live needs, with some slack
// for growth. It expects 0 < live <= capacity.
func ShouldCompact(capacity, live int) bool {
	const slack = 16
	spare := capacity - live
	return spare-slack > live
}

// Trim releases an empty slice's storage and copies a small remainder out of a large one.
func Trim[T any](items []T) []T {
	if len(items) == 0 {
		return nil
	}
	if ShouldCompact(cap(items), len(items)) {
		return slices.Clone(items)
	}
	return items
}
