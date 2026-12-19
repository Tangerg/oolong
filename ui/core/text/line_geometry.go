package text

import (
	"iter"
	"slices"
)

// Clusters retains source byte intervals while respecting independent span
// boundaries. Filtering can join source fragments, so To need not equal
// From plus the byte length of Text.
func (l Line) Clusters() iter.Seq[Cluster] {
	return func(yield func(Cluster) bool) {
		for cluster := range l.clusters() {
			if !yield(cluster) {
				return
			}
		}
	}
}

func (l Line) ColumnOf(at int) int {
	at = min(max(at, 0), l.ByteLen())
	column := 0
	for cluster := range l.Clusters() {
		if cluster.From >= at {
			break
		}
		column = advanceCluster(cluster.Text, column)
	}
	return column
}

func (l Line) OffsetAt(column int) int {
	if column <= 0 {
		return 0
	}
	used := 0
	for cluster := range l.Clusters() {
		next := advanceCluster(cluster.Text, used)
		if next > column {
			return cluster.From
		}
		used = next
	}
	return l.ByteLen()
}

func (l Line) NextCluster(at int) int {
	if at < 0 {
		return 0
	}
	for cluster := range l.Clusters() {
		if at < cluster.To {
			return cluster.To
		}
	}
	return l.ByteLen()
}

func (l Line) PrevCluster(at int) int {
	if at <= 0 {
		return 0
	}
	previous := 0
	for cluster := range l.Clusters() {
		if at <= cluster.From {
			return previous
		}
		if at <= cluster.To {
			return cluster.From
		}
		previous = cluster.From
	}
	return previous
}

// Slice keeps span appearance and independent boundaries at the requested byte
// interval. It panics for invalid indices, following ordinary Go slicing, and
// does not round a caller's range to grapheme boundaries.
func (l Line) Slice(from, to int) Line {
	if from < 0 || to < from || to > l.ByteLen() {
		panic("text: line slice out of range")
	}
	return l.copySlice(from, to)
}

func (l Line) copySlice(from, to int) Line {
	return slices.Collect(l.spans(from, to))
}

// Layout already has valid bounds and advances through the spans. Remeasuring
// the whole line at each soft break would make wrapping quadratic.
func (l Line) spans(from, to int) iter.Seq[Span] {
	return func(yield func(Span) bool) {
		if from == to {
			return
		}

		offset := 0
		for _, span := range l {
			end := offset + len(span.Text)
			if offset >= to {
				break
			}
			if end > from || span.Text == "" && span.BreakBefore && offset >= from {
				start := max(from-offset, 0)
				span.Text = span.Text[start:min(to-offset, len(span.Text))]
				if start > 0 {
					span.BreakBefore = false
				}
				if !yield(span) {
					return
				}
			}
			offset = end
		}
	}
}

func (l Line) WordAt(at int) (start, end int, ok bool) {
	if at < 0 || at >= l.ByteLen() {
		return 0, 0, false
	}
	var run Class
	var runStart int
	for cluster := range l.Clusters() {
		class := ClassOf(cluster.Text)
		if cluster.From > at {
			if !ok || class != run {
				break
			}
			end = cluster.To
			continue
		}
		if class != run {
			run, runStart = class, cluster.From
		}
		if at < cluster.To {
			switch class {
			case Space:
				return 0, 0, false
			case Punct:
				return cluster.From, cluster.To, true
			default:
				start, end, ok = runStart, cluster.To, true
			}
		}
	}
	return start, end, ok
}
