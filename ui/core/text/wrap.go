package text

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
)

type Wrapped struct {
	Line Line
	// Joined marks a row that continues the one before it.
	Joined bool
	// From and To are the bytes of the source this row comes from. Not all of them are
	// shown.
	From, To int
	// Column is where the row starts in the line without wrapping. Rows that split one tab
	// start at the same byte and at different columns.
	Column int
	// Gap is what the break before this row consumed, for joining the rows again. It is not
	// everything between the two rows, because the source also has bytes that are not
	// shown.
	Gap string
}

func (w Wrapped) Width() int { return w.Line.Width() }

func (w Wrapped) Draw(v grid.View, x, y int) int { return w.Line.Draw(v, x, y) }

// Wrap breaks the line into rows of at most width columns. It breaks at spaces, which it
// drops, and inside a word only if the word does not fit on a row of its own. A cluster wider
// than width gets a row and overflows it. A width that is not positive gives one row.
func (l Line) Wrap(width int) []Wrapped {
	rows, _ := l.WrapLimit(width, 0)
	return rows
}

// WrapLimit returns at most maxRows of the rows of [Line.Wrap], and whether there are more.
// A limit that is not positive means none.
func (l Line) WrapLimit(width, maxRows int) (rows []Wrapped, hidden bool) {
	return l.wrapInto(width, maxRows, nil)
}

func (l Line) fitsUnchanged(width int) bool {
	return len(l) == 1 && len(l[0].Text) <= width && !strings.Contains(l[0].Text, "\t") && displayable(l[0].Text)
}

func (l Line) wrapInto(width, maxRows int, dst []Wrapped) (rows []Wrapped, hidden bool) {
	size := l.ByteLen()
	if width <= 0 || l.fitsUnchanged(width) {
		return append(dst, Wrapped{Line: l.ExpandTabs(), To: size}), false
	}
	w := wrapper{unitBuffer: borrowUnits(), width: width, limit: maxRows}
	defer w.release()
	// The number of bytes says little: a line of controls or blanks may need one row.
	const initialRows = 64
	reserve := min(initialRows, size/width+1)
	if maxRows > 0 {
		reserve = min(reserve, maxRows)
	}
	w.rows = slices.Grow(dst, reserve)
	w.units = slices.Grow(w.units, min(size, width, maxBufferedUnits))
	hidden = w.wrap(l)
	if len(w.rows) == 0 {
		w.rows = append(w.rows, Wrapped{Line: Line{}, To: size})
	}
	return w.rows, hidden
}

type wrapper struct {
	width, limit int
	rows         []Wrapped
	column, used int
	gap          int

	// The buffer holds a row, the separator after it and an unfinished word. Of the separator only
	// the part that could fit is kept, but spaces counts all of it.
	*unitBuffer
	rowEnd, wordAt    int
	spaces, wordWidth int
}

func (w *wrapper) wrap(l Line) (hidden bool) {
	const (
		indent = iota
		word
		brokenWord
	)
	mode := indent
	for u := range l.eachUnit() {
		if w.full() {
			return true
		}
		if mode == indent && u.space {
			// Leading spaces become indentation only before a word. A blank line shows the ones that
			// fit.
			if len(w.rows) == 0 && w.used == w.width && !l.hasWord() {
				break
			}
			w.place(u)
			continue
		}
		switch {
		case u.space:
			w.acceptWord()
			w.spaces++
			if w.used+w.spaces <= w.width {
				w.units = append(w.units, u)
				w.wordAt++
			}
			mode = word
		case mode == brokenWord:
			w.place(u)
		default:
			mode = word
			w.units = append(w.units, u)
			w.wordWidth += u.width
			if w.wordWidth > w.width {
				w.acceptWord()
				mode = brokenWord
			}
		}
	}
	w.acceptWord()
	w.flush()
	// The last word can start a row beyond the limit. It then stays in the buffer.
	return len(w.units) != 0
}

func (l Line) hasWord() bool {
	for u := range l.eachUnit() {
		if !u.space {
			return true
		}
	}
	return false
}

func (w *wrapper) acceptWord() {
	word := w.units[w.wordAt:]
	if len(word) == 0 {
		return
	}
	// A long word breaks inside and only needs room for its first cluster.
	need := w.wordWidth
	if need > w.width {
		need = word[0].width
	}
	if w.used+w.spaces+need > w.width {
		w.units = w.units[:w.rowEnd]
		w.flush()
		w.gap = w.spaces
		w.column += w.spaces
	} else {
		w.used += w.spaces
		w.units = w.units[:w.wordAt]
	}
	// The word is in the same buffer. Units only move forward, so none is overwritten before
	// it was read.
	if w.wordWidth > w.width {
		for _, u := range word {
			w.place(u)
		}
	} else {
		w.units = append(w.units, word...)
		w.used += w.wordWidth
	}
	w.rowEnd, w.wordAt = len(w.units), len(w.units)
	w.wordWidth, w.spaces = 0, 0
}

func (w *wrapper) place(u unit) {
	if w.used+u.width > w.width {
		w.flush()
	}
	w.units = append(w.units, u)
	w.used += u.width
	if w.used > w.width {
		w.flush()
	}
	w.rowEnd, w.wordAt = len(w.units), len(w.units)
}

func (w *wrapper) full() bool { return w.limit > 0 && len(w.rows) == w.limit }

func (w *wrapper) flush() {
	if len(w.units) == 0 || w.full() {
		return
	}
	first, last := w.units[0], w.units[len(w.units)-1]
	w.rows = append(w.rows, Wrapped{
		Line: newLine(w.units), Joined: len(w.rows) > 0, Gap: strings.Repeat(" ", w.gap),
		Column: w.column, From: first.at, To: last.at + last.size,
	})
	w.column += w.used
	w.units = w.units[:0]
	w.used = 0
	w.gap = 0
}
