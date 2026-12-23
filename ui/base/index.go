package base

import "github.com/Tangerg/oolong/ui/core/layout"

// moveIndex adds by to at within [0, size) without overflow, and stops at the ends or
// wraps. An empty range returns -1.
func moveIndex(at, by, size int, wrap bool) int {
	if size <= 0 {
		return -1
	}
	if !wrap {
		return saturatingMove(at, by, size-1)
	}
	at = min(max(at, 0), size-1)
	by %= size
	if by >= 0 {
		if room := size - at; by >= room {
			return by - room
		}
		return at + by
	}
	back := -by // by is greater than -size, so negating it cannot overflow.
	if back > at {
		return size - (back - at)
	}
	return at - back
}

// saturatingMove adds by to at within [0, limit] without overflow.
func saturatingMove(at, by, limit int) int {
	limit = max(limit, 0)
	at = min(max(at, 0), limit)
	if by >= 0 {
		return min(layout.Sum(at, by), limit)
	}
	if by <= -at {
		return 0
	}
	return at + by
}
