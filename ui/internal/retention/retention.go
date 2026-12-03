// Package retention gives long-lived collections one capacity policy so a past
// burst does not become permanent storage.
package retention

import "slices"

// ShouldCompact reports whether a nonempty collection has more spare slots than
// live slots plus the slack allowed for ordinary growth. live must fit in capacity.
func ShouldCompact(capacity, live int) bool {
	const slack = 16
	spare := capacity - live
	return spare-slack > live
}

// Trim releases an emptied collection and detaches a small remainder from its peak.
func Trim[T any](items []T) []T {
	if len(items) == 0 {
		return nil
	}
	if ShouldCompact(cap(items), len(items)) {
		return slices.Clone(items)
	}
	return items
}
