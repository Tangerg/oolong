package grid

// cellRow always holds complete atoms. A continuation stores only the distance to
// its head.
type cellRow []Cell

func (r cellRow) head(x int) int { return x + min(int(r[x].span), 0) }

// firstHead returns the first atom that starts in [from, to), or to.
func (r cellRow) firstHead(from, to int) int {
	if from >= to {
		return to
	}
	head := r.head(from)
	if head < from {
		return min(head+r[head].Width(), to)
	}
	return from
}

func (r cellRow) cell(x int) Cell {
	c := r[x]
	if c.span < 0 {
		head := r[r.head(x)]
		c.Style, c.Link = head.Style, head.Link
	}
	return c
}

// replace clears every atom that touches [from, to). Columns outside keep their
// style and lose their link.
func (r cellRow) replace(from, to int) []Cell {
	r.cut(from)
	r.cut(to)
	return r[from:to]
}

func (r cellRow) cut(x int) {
	if x == len(r) || r[x].span >= 0 {
		return
	}
	head := r.head(x)
	blank := Cell{Style: r[head].Style}
	atom := r[head : head+r[head].Width()]
	for i := range atom {
		atom[i] = blank
	}
}

func (r cellRow) fill(from, to int, style Style) {
	cells := r.replace(from, to)
	for i := range cells {
		cells[i] = Cell{Style: style}
	}
}

func (r cellRow) writeAtom(x, width int, head Cell) {
	cells := r.replace(x, x+width)
	head.span = 0
	for offset := span(1); int(offset) < len(cells); offset++ {
		cells[offset] = Cell{span: -offset}
		head.span = offset
	}
	cells[0] = head
}
