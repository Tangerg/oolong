package text

// Edit replaces a range of bytes in a document, for its text and for its marks.
type Edit struct {
	// Start and End are the range replaced, the end exclusive.
	Start, End int
	Text       string
}

// Apply returns the document with the edit made. A range outside the document is limited to
// it and a reversed one is turned around.
func (e Edit) Apply(document string) string {
	e = e.within(len(document))
	if e.empty() {
		return document
	}
	return document[:e.Start] + e.Text + document[e.End:]
}

// Delta returns by how much a document of n bytes grows, which is negative if it shrinks.
func (e Edit) Delta(n int) int {
	e = e.within(n)
	return e.delta()
}

func (e Edit) bounds(n int) (start, end int) {
	n = max(n, 0)
	start, end = e.Start, e.End
	if start > end {
		start, end = end, start
	}
	start = min(max(start, 0), n)
	end = min(max(end, start), n)
	return start, end
}

func (e Edit) within(n int) Edit {
	e.Start, e.End = e.bounds(n)
	return e
}

func (e Edit) delta() int { return len(e.Text) - (e.End - e.Start) }

// empty reports an edit that changes no document. One that replaces bytes with as many
// others may change it.
func (e Edit) empty() bool { return e.Start == e.End && e.Text == "" }

// Mark attaches something to a range of bytes and moves with it. ID and Kind belong to the
// caller.
type Mark[K any] struct {
	ID   uint64
	Kind K
	// Start and End are the range, the end exclusive.
	Start, End int
	// Atomic marks stand for something as a whole. An edit inside one removes it.
	Atomic bool
}

func (m Mark[K]) Empty() bool { return m.Start >= m.End }

// Intersects reports whether [start, end) reaches into the mark. An empty range is a caret
// and does not when it sits on an edge. An empty mark and a reversed range never do.
func (m Mark[K]) Intersects(start, end int) bool {
	return !m.Empty() && start <= end && start < m.End && m.Start < end
}

// Shift moves the marks of a document of n bytes over the edit. It works in place and returns
// marks without the ones the edit destroyed.
//
// Text inserted at the start of a mark goes before it, and text inserted at its end after it.
// An edit that reaches into an atomic mark destroys it. Any other mark grows over what
// replaced a part of it, and is destroyed when the edit replaced all of it.
func (e Edit) Shift[K any](marks []Mark[K], n int) []Mark[K] {
	e = e.within(n)
	if e.empty() {
		return marks
	}
	kept := marks[:0]
	for _, m := range marks {
		if e.Start < e.End && e.Start <= m.Start && e.End >= m.End || m.Atomic && m.Intersects(e.Start, e.End) {
			continue
		}
		m.Start, m.End = e.opens(m.Start), e.closes(m.End)
		if m.Empty() {
			continue
		}
		kept = append(kept, m)
	}
	clear(marks[len(kept):])
	return kept
}

// Text inserted exactly at the start of something goes before it.
func (e Edit) opens(at int) int {
	switch {
	case at < e.Start:
		return at
	case at >= e.End:
		return at + e.delta()
	default:
		return e.Start
	}
}

// Text inserted exactly at the end of something goes after it.
func (e Edit) closes(at int) int {
	switch {
	case at <= e.Start:
		return at
	case at >= e.End:
		return at + e.delta()
	default:
		return e.Start + len(e.Text)
	}
}
