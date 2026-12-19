package text

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
)

type Wrapped struct {
	Line Line
	// Joined marks a row that continues the line above it rather than starting a
	// line of its own. Anything rejoining rows — copying a selection, say — needs
	// to know which line breaks were the text's and which were the width's.
	Joined bool
	// From and To retain the source byte interval so selection and search can
	// map through wrapping. They describe provenance: tabs may be expanded,
	// controls dropped, and break whitespace excluded from the displayed row.
	From, To int
	// Column is the row's start in the unwrapped display line. Rows that
	// split one tab share a source byte but start at different columns.
	Column int
	// Gap is the text the break before this row consumed, which rejoining it to the
	// row above has to put back.
	//
	// It is content, and it is here because the wrap is the only thing that knows it.
	// The bytes between one row's end and the next row's start are not it: that is
	// where everything the wrap decided not to lay out ends up. See [dropped].
	Gap string
}

func (w Wrapped) Width() int { return w.Line.Width() }

func (w Wrapped) Draw(v grid.View, x, y int) int { return w.Line.Draw(v, x, y) }

// Wrap breaks the line into rows of at most width columns. A grapheme wider than
// width gets a row of its own and overflows it, since splitting or dropping it
// would misstate the text.
//
// Breaks are preferred at spaces, and a word longer than the width is broken
// between grapheme clusters instead. The run of spaces at a break is consumed:
// it hangs off neither the end of one row nor the start of the next. Styles
// survive every break.
//
// A width of zero or less returns the line whole: a caller with no width to lay out
// in is better served by text it can measure than by text silently thrown away.
// Whole, but still laid out, because a row is what a terminal would be shown.
func (l Line) Wrap(width int) []Wrapped {
	if width <= 0 {
		return []Wrapped{{Line: l.ExpandTabs(), To: l.ByteLen()}}
	}
	size := l.ByteLen()
	w := wrapper{
		width: width,
		rows:  make([]Wrapped, 0, size/width+1),
		units: make([]unit, 0, 2*min(size, width)+1),
	}
	for u := range l.eachUnit() {
		if u.space {
			w.endWord()
			w.hold(u)
			continue
		}
		w.add(u)
		w.wordWidth += u.width
		if w.wordWidth > w.width {
			w.breakWord()
		}
	}
	w.endWord()
	return w.finish(size)
}

// wrapper lays out a line's units in order without keeping them all. Held spaces
// are kept out of the current row until something follows them, which is what
// lets a break consume them.
//
// Widths add without saturation: every unit is at most a tab stop wide and comes
// from at least one byte of the line, so no sum can approach the int range.
type wrapper struct {
	width int
	rows  []Wrapped

	// units is a window onto consecutive units of the line: the row being laid
	// out, [rowStart, rowEnd); the spaces held after it, [heldStart, heldEnd); and
	// the word being read, from heldEnd on. Laying out moves these bounds rather
	// than units, and units before rowStart are done with. A break consumes held
	// spaces, so heldStart passes rowEnd only until the row starts after them.
	units                                []unit
	rowStart, rowEnd, heldStart, heldEnd int
	rowWidth, heldWidth, wordWidth       int
	column                               int
	// breaking means the word is wider than a row. Whatever follows, it is broken
	// between graphemes, which is decided one unit at a time, so its units are laid
	// out as they arrive rather than kept until the word ends.
	breaking bool

	// rowGap is what a break consumed before the row now accumulating.
	rowGap string
}

// add appends the next unit, first dropping finished units when that saves
// growing. It compacts only when at least a third of the window is finished, so
// each unit is moved at most twice on average however long the line.
func (w *wrapper) add(u unit) {
	if len(w.units) == cap(w.units) && w.rowStart > 0 {
		live := w.units[w.rowStart:]
		if len(live) > 2*w.rowStart {
			w.units = append(make([]unit, 0, 2*cap(w.units)), live...)
		} else {
			w.units = append(w.units[:0], live...)
		}
		w.rowEnd -= w.rowStart
		w.heldStart -= w.rowStart
		w.heldEnd -= w.rowStart
		w.rowStart = 0
	}
	w.units = append(w.units, u)
}

// hold follows endWord, so the word is empty and the held run ends the window.
func (w *wrapper) hold(u unit) {
	w.add(u)
	w.heldEnd = len(w.units)
	w.heldWidth += u.width
}

func (w *wrapper) rowEmpty() bool { return w.rowStart == w.rowEnd }

// placeHeld moves the first held space into the row it follows.
func (w *wrapper) placeHeld() {
	w.rowWidth += w.units[w.heldStart].width
	w.heldWidth -= w.units[w.heldStart].width
	w.heldStart++
	w.rowEnd = w.heldStart
}

func (w *wrapper) takeHeld() {
	w.rowEnd = w.heldEnd
	w.heldStart = w.heldEnd
	w.rowWidth += w.heldWidth
	w.heldWidth = 0
}

// breakAtHeld gives the held spaces to a break: the row before them ends, and
// they become the gap of the row that follows.
func (w *wrapper) breakAtHeld() {
	if !w.rowEmpty() {
		w.breakRow()
	}
	var consumed strings.Builder
	for _, u := range w.units[w.heldStart:w.heldEnd] {
		consumed.WriteString(u.cluster)
	}
	w.rowGap += consumed.String()
	w.column += w.heldWidth
	w.heldStart = w.heldEnd
	w.rowStart, w.rowEnd = w.heldEnd, w.heldEnd
	w.heldWidth = 0
}

// atLineStart reports that nothing of the line has been laid out yet. Spaces held
// there are indentation, not the separator of a break, so they must not become a
// row's Gap: a gap is reversible only on a row that continues the one above it.
func (w *wrapper) atLineStart() bool { return len(w.rows) == 0 && w.rowEmpty() }

// layHeld places held spaces as content, breaking where they reach the width.
func (w *wrapper) layHeld() {
	for w.heldStart < w.heldEnd {
		if !w.rowEmpty() && w.rowWidth+w.units[w.heldStart].width > w.width {
			w.breakRow()
		}
		w.placeHeld()
	}
}

func (w *wrapper) breakRow() {
	units := w.units[w.rowStart:w.rowEnd]
	row := Wrapped{Line: line(units), Joined: len(w.rows) > 0, Gap: w.rowGap, Column: w.column}
	if n := len(units); n > 0 {
		first, last := units[0], units[n-1]
		row.From, row.To = first.at, last.at+last.size
	}
	w.rows = append(w.rows, row)
	w.rowStart = w.rowEnd
	w.column += w.rowWidth
	w.rowWidth = 0
	w.rowGap = ""
}

// endWord lays out the word that a space or the end of the line just closed.
func (w *wrapper) endWord() {
	switch {
	case w.breaking:
		w.breaking = false
	case w.heldEnd == len(w.units):
		return
	case w.rowWidth+w.heldWidth+w.wordWidth <= w.width:
		w.takeHeld()
		w.placeWord()
	case w.atLineStart():
		w.layHeld()
		if w.rowWidth+w.wordWidth > w.width {
			w.breakRow()
		}
		w.placeWord()
	default:
		w.breakAtHeld()
		w.placeWord()
	}
	w.heldStart, w.heldEnd = len(w.units), len(w.units)
	w.wordWidth = 0
}

func (w *wrapper) placeWord() {
	w.rowEnd = len(w.units)
	w.rowWidth += w.wordWidth
}

// breakWord lays out the units of a word wider than a row that have arrived so
// far, first settling the spaces held before it.
func (w *wrapper) breakWord() {
	if !w.breaking && w.heldStart < w.heldEnd {
		switch {
		case w.rowWidth+w.heldWidth+w.units[w.heldEnd].width <= w.width:
			w.takeHeld()
		case w.atLineStart():
			w.layHeld()
		default:
			w.breakAtHeld()
		}
	}
	w.breaking = true
	for w.rowEnd < len(w.units) {
		width := w.units[w.rowEnd].width
		switch {
		case w.rowWidth+width <= w.width:
			w.rowEnd++
			w.rowWidth += width
		case w.rowEmpty():
			// A display atom wider than the whole row gets a row to itself and
			// overflows it, because the alternative is splitting or dropping it.
			w.rowEnd++
			w.rowWidth += width
			w.breakRow()
		default:
			// Leaves the row short rather than splitting a display atom.
			w.breakRow()
		}
	}
}

// finish lays out the spaces the line ends with as far as they fit. A line with no
// units at all still has one row, which claims the whole line as its source.
func (w *wrapper) finish(size int) []Wrapped {
	for w.heldStart < w.heldEnd && w.rowWidth+w.units[w.heldStart].width <= w.width {
		w.placeHeld()
	}
	if !w.rowEmpty() {
		w.breakRow()
	}
	if len(w.rows) == 0 {
		w.rows = append(w.rows, Wrapped{Line: Line{}, To: size})
	}
	return w.rows
}
