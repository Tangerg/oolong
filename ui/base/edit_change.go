package base

// ChangeMap maps document byte positions from one revision to its successor.
// One command can change several disjoint ranges. The zero map is the identity.
type ChangeMap struct {
	Before, After uint64
	first         changedSpan
	more          []changedSpan
}

// Spans are ordered, disjoint and immutable after publication. The start in
// the new document follows from the preceding span's cumulative displacement.
type changedSpan struct {
	start, oldEnd, newEnd int
}

func singleChange(start, oldEnd, newEnd int) ChangeMap {
	return ChangeMap{first: changedSpan{start: start, oldEnd: oldEnd, newEnd: newEnd}}
}

// Bounds returns the smallest interval covering the edits, with a shared
// start and exclusive ends in the previous and current documents.
// Unchanged text can lie inside these bounds. Use Position to track it.
func (c ChangeMap) Bounds() (start, oldEnd, newEnd int) {
	last := c.first
	if len(c.more) > 0 {
		last = c.more[len(c.more)-1]
	}
	return c.first.start, last.oldEnd, last.newEnd
}

// Position maps an offset through the committed replacements. Interior
// positions retain as much distance from each start as fits. An insertion
// boundary follows the inserted text. The consuming layout snaps the result
// to its text boundaries.
func (c ChangeMap) Position(offset int) int {
	if offset < c.first.start {
		return max(offset, 0)
	}
	span := c.first
	delta := 0
	for _, next := range c.more {
		if offset < next.start {
			break
		}
		delta = span.newEnd - span.oldEnd
		span = next
	}
	if offset >= span.oldEnd {
		return span.newEnd + (offset - span.oldEnd)
	}
	return min(offset+delta, span.newEnd)
}

func (c ChangeMap) inverse() ChangeMap {
	previous := c.first
	inverse := singleChange(previous.start, previous.newEnd, previous.oldEnd)
	for _, span := range c.more {
		start := span.start + (previous.newEnd - previous.oldEnd)
		inverse.more = append(inverse.more, changedSpan{start: start, oldEnd: span.newEnd, newEnd: span.oldEnd})
		previous = span
	}
	return inverse
}
