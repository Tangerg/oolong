package grid

import "slices"

// minShiftOverlap is how many rows a scroll has to keep to be worth trying.
const minShiftOverlap = 2

// verticalShift moves the rows in [top, bottom) up for a positive delta and down for
// a negative one.
type verticalShift struct {
	top, bottom int
	delta       int
}

// changedBand returns the rows [top, bottom) that hold every difference. The
// surfaces must have one size.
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

// detectShifts returns at most one shift in each direction: the smallest, which
// keeps the most rows.
func detectShifts(prev, next *Surface, top, bottom int) []verticalShift {
	if !diffable(prev, next) || prev.h <= minShiftOverlap {
		return nil
	}
	// Scrolling would also move native content.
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

// rowOverlap returns the longest suffix of from that is a prefix of to. KMP failure
// links keep it linear even if many rows are equal.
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
