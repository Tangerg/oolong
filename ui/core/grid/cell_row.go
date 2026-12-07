package grid

// A surface row always contains complete atoms. A continuation stores only the
// offset to its head. Inspection projects the head's appearance onto that column.
type cellRow []Cell

func (r cellRow) head(x int) int { return x + min(int(r[x].span), 0) }

// firstHead returns the first atom owned by [from,to), or to if there is none.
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

// Replacing [from,to) consumes all atoms inside it. Only atoms crossing an
// edge need repair. Their exposed columns keep the old style and lose the link.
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
