package latex

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"codeberg.org/go-latex/latex/mtex/symbols"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

// class is the class of an atom in TeX. The space between two atoms depends on both of
// their classes.
type class uint8

const (
	ord class = iota
	op
	bin
	rel
	opening
	closing
	punct
	// glue is a space from the source. It is not an atom, so its neighbors also get the
	// space of their classes.
	glue
)

// The spaces between two atoms, from chapter 18 of the TeXbook without the class Inner.
// Thin, medium and thick ones all take one column. An unscripted one is left out within
// scripts.
const (
	tight = iota
	spaced
	unscripted
)

var spacing = [glue][glue]uint8{
	ord:     {tight, spaced, unscripted, unscripted, tight, tight, tight},
	op:      {spaced, spaced, tight, unscripted, tight, tight, tight},
	bin:     {unscripted, unscripted, tight, tight, unscripted, tight, tight},
	rel:     {unscripted, unscripted, tight, tight, unscripted, tight, tight},
	opening: {},
	closing: {tight, spaced, unscripted, unscripted, tight, tight, tight},
	punct:   {unscripted, unscripted, tight, unscripted, unscripted, unscripted, unscripted},
}

// classOf uses the symbol sets of go-latex, which come from matplotlib. The first cases
// correct them where plain TeX differs.
func classOf(name string) class {
	switch name {
	case ".", `\dots`:
		// A period can be a decimal point. For dots TeX's class Inner would put a space on
		// both sides.
		return ord
	case "!":
		return closing
	case `\colon`:
		return punct
	case `\dotplus`:
		return bin
	case `\to`, `\ne`:
		return rel
	}
	switch {
	case symbols.BinaryOperators.Has(name):
		return bin
	case symbols.RelationSymbols.Has(name), symbols.ArrowSymbols.Has(name):
		return rel
	case symbols.PunctuationSymbols.Has(name):
		return punct
	case symbols.LeftDelim.Has(name):
		return opening
	case symbols.RightDelim.Has(name):
		return closing
	case symbols.OverUnderSymbols.Has(name), symbols.DropSubSymbols.Has(name):
		return op
	default:
		return ord
	}
}

// edge is how the text of an atom begins or ends. A symbol spelled as a word must not touch
// a letter, or \alpha\beta would read as one name in ASCII.
type edge uint8

const (
	blank edge = iota
	letter
	word
)

// edges returns how shown begins and ends. Only the ASCII spelling of a symbol counts as a
// word.
func edges(shown string, spelled bool) (leading, trailing edge) {
	if spelled && utf8.RuneCountInString(shown) > 1 && !strings.ContainsFunc(shown, notLetter) {
		return word, word
	}
	first, _ := utf8.DecodeRuneInString(shown)
	last, _ := utf8.DecodeLastRuneInString(shown)
	return alphanumeric(first), alphanumeric(last)
}

func notLetter(value rune) bool { return !unicode.IsLetter(value) }

func alphanumeric(value rune) edge {
	if unicode.IsLetter(value) || unicode.IsDigit(value) {
		return letter
	}
	return blank
}

// item is an atom and what its spacing depends on.
type item struct {
	box
	class             class
	leading, trailing edge
	// skip is the space from the source before the item, in columns. It can be negative.
	skip int
}

func symbolItem(shown string, class class, spelled bool, style grid.Style) item {
	leading, trailing := edges(shown, spelled)
	return item{box: atom(text.Of(shown, style)), class: class, leading: leading, trailing: trailing}
}

func glueItem(columns int) item {
	return item{class: glue, skip: columns}
}

// list is a sequence of atoms. after is the space from the source behind the last one.
type list struct {
	atoms []item
	after int
}

func (l *list) add(next item) {
	if next.class == glue {
		l.after += next.skip
		return
	}
	next.skip = l.after
	l.atoms = append(l.atoms, next)
	l.after = 0
}

// set places the atoms on one baseline and returns them as one ordinary atom.
func (l *list) set(script bool) item {
	// Braces around a single atom only reset its class.
	if len(l.atoms) == 1 && l.atoms[0].skip <= 0 && l.after <= 0 {
		a := l.atoms[0]
		return item{box: a.box, leading: a.leading, trailing: a.trailing}
	}
	l.reclassify()
	out := item{}
	n := 0
	for _, atom := range l.atoms {
		n += len(atom.marks)
	}
	out.marks = make([]mark, 0, n)
	for i, atom := range l.atoms {
		gap := atom.skip
		if i > 0 {
			gap = gapBetween(l.atoms[i-1], atom, script)
		}
		out.add(atom.box, out.width+max(gap, 0), 0)
	}
	out.width += max(l.after, 0)
	if len(l.atoms) > 0 {
		if l.atoms[0].skip <= 0 {
			out.leading = l.atoms[0].leading
		}
		if l.after <= 0 {
			out.trailing = l.atoms[len(l.atoms)-1].trailing
		}
	}
	return out
}

// reclassify applies TeX's rule that a binary operator without an operand on each side is
// ordinary, such as a minus sign at the start.
func (l *list) reclassify() {
	atoms := l.atoms
	for i := range atoms {
		switch atoms[i].class {
		case bin:
			if i == 0 {
				atoms[i].class = ord
				continue
			}
			switch atoms[i-1].class {
			case bin, op, rel, opening, punct:
				atoms[i].class = ord
			default:
			}
		case rel, closing, punct:
			if i > 0 && atoms[i-1].class == bin {
				atoms[i-1].class = ord
			}
		default:
		}
	}
	if last := len(atoms) - 1; last >= 0 && atoms[last].class == bin {
		atoms[last].class = ord
	}
}

// gapBetween keeps one column between a word and a letter, even if the source takes space
// away.
func gapBetween(left, right item, script bool) int {
	gap := right.skip
	switch spacing[left.class][right.class] {
	case spaced:
		gap++
	case unscripted:
		if !script {
			gap++
		}
	}
	if left.trailing != blank && right.leading != blank && (left.trailing == word || right.leading == word) {
		gap = max(gap, 1)
	}
	return gap
}
