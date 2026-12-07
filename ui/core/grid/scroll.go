package grid

import "slices"

// minShiftOverlap is how many rows a shift must carry over for it to be worth
// asking the terminal to move them. Below that there is nothing to save.
const minShiftOverlap = 2

// verticalShift is a whole-width move of the rows in [top, bottom). A positive
// delta moves them up, a negative one down, and the rows the move exposes are
// repainted afterwards.
type verticalShift struct {
	top, bottom int
	delta       int
}

// changedBand is the run of rows [top, bottom) outside of which prev and next are
// identical, and is empty when nothing changed. Both surfaces have one size.
func changedBand(prev, next *Surface) (top, bottom int) {
	for top < next.h && rowEqual(prev, top, next, top) {
		top++
	}
	bottom = next.h
	for bottom > top && rowEqual(prev, bottom-1, next, bottom-1) {
		bottom--
	}
	return top, bottom
}

// detectShifts finds the row shifts that would turn prev into next within their
// changed band: at most one upward and one downward candidate.
//
// Everything outside the band is known to be identical and can be left out of the
// scrolling region. Within a direction the smallest shift wins, because it is the
// one that carries the most rows over and exposes the fewest.
func detectShifts(prev, next *Surface, top, bottom int) []verticalShift {
	if !diffable(prev, next) || prev.h <= minShiftOverlap {
		return nil
	}
	// Scrolling would also move terminal-native placements.
	if len(prev.paints) > 0 || len(next.paints) > 0 {
		return nil
	}
	height := bottom - top
	if height <= minShiftOverlap {
		return nil
	}

	links := make([]int, height-1)
	var shifts []verticalShift
	if overlap := rowOverlap(prev, next, top, bottom, links); overlap >= minShiftOverlap {
		shifts = append(shifts, verticalShift{top: top, bottom: bottom, delta: height - overlap})
	}
	if overlap := rowOverlap(next, prev, top, bottom, links); overlap >= minShiftOverlap {
		shifts = append(shifts, verticalShift{top: top, bottom: bottom, delta: overlap - height})
	}
	return shifts
}

// A shift preserves a suffix of from equal to a prefix of to. KMP failure
// links skip overlaps already disproved, even in a long band of identical rows.
func rowOverlap(from, to *Surface, top, bottom int, links []int) int {
	size := bottom - top - 1
	if rowsEqual(from, top+1, to, top, size) {
		return size
	}
	extend := func(surface *Surface, row, matched int) int {
		for !rowEqual(surface, row, to, top+matched) {
			if matched == 0 {
				return 0
			}
			matched = links[matched-1]
		}
		return matched + 1
	}
	links[0] = 0
	for i := 1; i < size; i++ {
		links[i] = extend(to, top+i, links[i-1])
	}
	matched := 0
	for row := top + 1; row < bottom; row++ {
		matched = extend(from, row, matched)
	}
	return matched
}

func (v verticalShift) exposed() (y0, y1 int) {
	if v.delta > 0 {
		return v.bottom - v.delta, v.bottom
	}
	return v.top, v.top - v.delta
}

func diffable(a, b *Surface) bool {
	return a != nil && b != nil &&
		a.w == b.w && a.h == b.h && a.w > 0 && a.h > 0 &&
		len(a.cells) == a.w*a.h && len(b.cells) == b.w*b.h
}

func rowEqual(a *Surface, ay int, b *Surface, by int) bool {
	return slices.Equal(a.row(ay), b.row(by))
}

func rowsEqual(a *Surface, aTop int, b *Surface, bTop, n int) bool {
	for i := range n {
		if !rowEqual(a, aTop+i, b, bTop+i) {
			return false
		}
	}
	return true
}
