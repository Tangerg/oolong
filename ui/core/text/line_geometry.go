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

func (l Line) asciiPrefix(limit int) (int, bool) {
	width := 0
	for i := range l {
		s := l[i].Text
		n, ok := asciiPrefix(s, limit-width)
		if !ok {
			return 0, false
		}
		width += n
		if n < len(s) {
			break
		}
	}
	return width, true
}

// NormalizeOffset clamps a byte offset to this line. Inside a displayed
// cluster, Forward moves to the end and Backward to the start. Filtering and
// explicit span breaks can give a line different boundaries from its source.
// An unknown affinity panics before clamping.
func (l Line) NormalizeOffset(at int, affinity Affinity) int {
	if err := affinity.Validate(); err != nil {
		panic(err)
	}
	if at <= 0 {
		return 0
	}
	if offset, ok := l.asciiPrefix(at); ok {
		return offset
	}
	for cluster := range l.clusters() {
		if at <= cluster.From || at == cluster.To {
			return at
		}
		if at < cluster.To {
			if affinity == Backward {
				return cluster.From
			}
			return cluster.To
		}
	}
	return min(at, l.ByteLen())
}

// ColumnOf returns the width of all display clusters starting before at.
// Offsets outside the source clamp to the nearest end of the line.
func (l Line) ColumnOf(at int) int {
	offsets := [...]int{at}
	l.MapColumns(offsets[:])
	return offsets[0]
}

// MapColumns replaces sorted source byte offsets with their display columns
// in one pass. It clamps like ColumnOf and panics if offsets are out of order.
func (l Line) MapColumns(offsets []int) {
	if !slices.IsSorted(offsets) {
		panic("text: byte offsets out of order")
	}
	l.mapColumns(offsets, false)
}

// MapColumnRanges converts sorted pairs of source byte offsets to half-open
// column ranges in place. A nonempty range covers every cluster it touches.
// An empty range stays empty at ColumnOf's column. Offsets clamp to the line.
// It panics before writing if any offset is out of order or unpaired.
func (l Line) MapColumnRanges(offsets []int) {
	if len(offsets)%2 != 0 || !slices.IsSorted(offsets) {
		panic("text: expected ordered pairs of byte offsets")
	}
	l.mapColumns(offsets, true)
}

func (l Line) mapColumns(offsets []int, ranges bool) {
	if len(offsets) == 0 {
		return
	}
	last := offsets[len(offsets)-1]
	if last <= 0 {
		clear(offsets)
		return
	}
	if width, ok := l.asciiPrefix(last); ok {
		for i, at := range offsets {
			offsets[i] = min(max(0, at), width)
		}
		return
	}
	l.mapClusters(offsets, ranges)
}

func (l Line) mapClusters(offsets []int, ranges bool) {
	column := 0
	for cluster := range l.clusters() {
		left := column
		column = advanceCluster(cluster.Text, left)
		for len(offsets) > 0 && offsets[0] < cluster.To {
			// Inside the cluster only the start of a nonempty pair
			// rounds down. Ordinary caret offsets always round up.
			if offsets[0] <= cluster.From || ranges && len(offsets)%2 == 0 && offsets[0] < offsets[1] {
				offsets[0] = left
			} else {
				offsets[0] = column
			}
			offsets = offsets[1:]
		}
		if len(offsets) == 0 {
			return
		}
	}
	for i := range offsets {
		offsets[i] = column
	}
}

func (l Line) OffsetAt(column int) int {
	if column <= 0 {
		return 0
	}
	if offset, ok := l.asciiPrefix(column); ok {
		return offset
	}
	return l.clusterOffset(column)
}

func (l Line) clusterOffset(column int) int {
	used := 0
	for cluster := range l.clusters() {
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
	for cluster := range l.clusters() {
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
	for cluster := range l.clusters() {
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
	for cluster := range l.clusters() {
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
