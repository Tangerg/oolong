package layout

import "math/bits"

// Translate returns at+delta, saturating at the integer limits.
func Translate(at, delta int) int {
	switch {
	case delta > 0 && at > maxInt-delta:
		return maxInt
	case delta < 0 && at < minInt-delta:
		return minInt
	default:
		return at + delta
	}
}

// Relative returns at-origin, saturating at the integer limits.
func Relative(at, origin int) int {
	switch {
	case origin > 0 && at < minInt+origin:
		return minInt
	case origin < 0 && at > maxInt+origin:
		return maxInt
	default:
		return at - origin
	}
}

// Sum adds extents, saturating at the largest int. A negative one counts as zero.
func Sum(extents ...int) int {
	total := 0
	for _, extent := range extents {
		extent = max(extent, 0)
		if extent > maxInt-total {
			return maxInt
		}
		total += extent
	}
	return total
}

// Remaining returns what is left of total, at least zero. A negative extent counts as
// zero.
func Remaining(total int, used ...int) int {
	total = max(total, 0)
	for _, extent := range used {
		extent = max(extent, 0)
		if extent >= total {
			return 0
		}
		total -= extent
	}
	return total
}

// Scale returns total*part/whole rounded down and limited to [0, total], without
// overflow.
func Scale(total, part, whole int) int {
	quotient, _ := proportion(total, part, whole)
	return narrow(quotient)
}

// ScaleNearest is [Scale] rounded to the nearest integer, halves up. Use it to map a
// value to a cell and the cell back to a value: rounding down twice ends a cell too low.
func ScaleNearest(total, part, whole int) int {
	quotient, halfway := proportion(total, part, whole)
	if halfway {
		quotient++
	}
	return narrow(quotient)
}

// proportion is total*part/whole rounded down, and whether the fraction it drops is at
// least one half.
func proportion(total, part, whole int) (quotient uint64, halfway bool) {
	if total <= 0 || part <= 0 || whole <= 0 {
		return 0, false
	}
	if part >= whole {
		return uint64(total), false
	}
	hi, lo := bits.Mul64(uint64(total), uint64(part))
	quotient, remainder := bits.Div64(hi, lo, uint64(whole))
	// Doubling the remainder could overflow.
	return quotient, remainder > 0 && remainder >= uint64(whole)-remainder
}

func narrow(quotient uint64) int {
	if quotient > uint64(maxInt) {
		return maxInt
	}
	return int(quotient)
}
