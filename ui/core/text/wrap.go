package text

import (
	"slices"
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
	rows, _ := l.WrapLimit(width, 0)
	return rows
}

// WrapLimit returns up to maxRows of [Line.Wrap] and reports whether another
// row would follow. A nonpositive limit leaves the line uncapped. Gaps and
// source coordinates belong to the returned rows exactly as in a full wrap.
func (l Line) WrapLimit(width, maxRows int) (rows []Wrapped, hidden bool) {
	return l.wrapInto(width, maxRows, nil)
}

// A displayable span without tabs uses at most one column per byte.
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
	// Bytes alone predict neither output height nor live units. A line of
	// filtered controls or trailing blanks may need only one row.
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

	// The window contains a committed row, a separator and an unfinished
	// word. Only the prefix of the separator that could fit is kept.
	// Every space, including each column of a tab, still counts in spaces.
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
			// Only a first word can turn overflowing leading spaces into
			// indentation. A blank line shows just the spaces that fit.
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
	// A final word can start a row beyond the limit. Only a row that
	// actually reached the result consumes its units.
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
	// A long word breaks between graphemes and only needs room for its first one.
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
	// The word shares the window. Placement can only move units toward
	// the front, never overwriting a unit before it is read.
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
		Line: line(w.units), Joined: len(w.rows) > 0, Gap: strings.Repeat(" ", w.gap),
		Column: w.column, From: first.at, To: last.at + last.size,
	})
	w.column += w.used
	w.units = w.units[:0]
	w.used = 0
	w.gap = 0
}
