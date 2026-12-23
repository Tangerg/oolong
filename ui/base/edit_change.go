package base

// ChangeMap maps byte offsets of a document to its next revision. The zero value changes
// nothing.
type ChangeMap struct {
	Before, After uint64
	first         changedSpan
	more          []changedSpan
}

// changedSpan is one replaced range. Spans are ordered and disjoint, and each new start is
// shifted by the spans before it.
type changedSpan struct {
	start, oldEnd, newEnd int
}

func singleChange(start, oldEnd, newEnd int) ChangeMap {
	return ChangeMap{first: changedSpan{start: start, oldEnd: oldEnd, newEnd: newEnd}}
}

// Bounds returns the smallest range that covers all changes: its start, and its end in the
// old and in the new document. Text inside it can be unchanged.
func (c ChangeMap) Bounds() (start, oldEnd, newEnd int) {
	last := c.first
	if len(c.more) > 0 {
		last = c.more[len(c.more)-1]
	}
	return c.first.start, last.oldEnd, last.newEnd
}

// Position maps an offset to the new document. Inside replaced text it keeps its distance
// from the start as far as possible, and at an insertion it goes behind the new text. The
// result can lie inside a grapheme cluster.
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
