package latex

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"codeberg.org/go-latex/latex/mtex/symbols"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

// class is a TeX math atom class. Space between neighbouring atoms belongs to
// the pair of classes, never to a glyph: a minus sign that opens a list stays
// against its operand, and a function name stays apart from its argument.
type class uint8

const (
	ord class = iota
	op
	bin
	rel
	opening
	closing
	punct
	// glue is space the source wrote explicitly. It is not an atom, so the
	// atoms on either side still space each other by their own classes.
	glue
)

// TeXbook chapter 18 spaces each pair of atoms by this table, less the Inner
// class, which this renderer never forms. A terminal column is the smallest
// space it can draw, so thin, medium and thick spaces all take one; the
// table's parenthesised entries are the unscripted ones, which vanish in
// scripts. Pairs that binary reclassification rules out are tight.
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

// classOf follows go-latex's symbol sets, which carry matplotlib's spacing
// rules; the cases before them are where TeX's plain format classes a symbol
// differently, or where an alias resolves to a classed symbol's glyph.
func classOf(name string) class {
	switch name {
	case ".", `\dots`:
		// A decimal point is ordinary. Inner dots would take a thin space on
		// both sides, wider than the terms they stand for once it is a column.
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

// edge is the glyph an atom presents to a neighbour on the baseline. A symbol
// spelled as a word must not run into an adjacent letter, or ASCII output reads
// \alpha\beta as one name.
type edge uint8

const (
	blank edge = iota
	letter
	word
)

// edges reports what a symbol's text presents to its neighbours. Only an ASCII
// spelling of a glyph can be a word: a function name is the author's own text,
// and a literal is a single grapheme.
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

// item is a parsed atom with what its neighbours need to space it.
type item struct {
	box
	class             class
	leading, trailing edge
	// Explicit spacing before this item, in columns. Glue contributes
	// spacing to the next item without placing a symbol of its own.
	skip int
}

func symbolItem(shown string, class class, spelled bool, style grid.Style) item {
	leading, trailing := edges(shown, spelled)
	// The parser has already separated whitespace and validated the formula.
	return item{box: atom(text.Of(shown, style)), class: class, leading: leading, trailing: trailing}
}

func glueItem(columns int) item {
	return item{class: glue, skip: columns}
}

// list is one math list as the parser reads it: its atoms, the explicit glue
// written before each of them, and the glue after the last.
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

// set places the atoms on one baseline as a single ordinary atom.
func (l *list) set(script bool) item {
	// Braces around a single atom reset its class but keep its layout.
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

// reclassify applies TeX's rule that a binary operator needs an operand on
// each side: one that opens the list, follows another operator, or meets a
// relation, closing or punctuation is ordinary, as a unary minus is.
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

// gapBetween adds the space the classes of two neighbours call for to the glue
// written between them. A word keeps a column from an adjacent letter even
// against negative glue, since nothing else would tell the two apart.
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
