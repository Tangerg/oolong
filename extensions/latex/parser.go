package latex

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

const maxFormulaDepth = 256

type formulaToken uint8

const (
	formulaLiteral formulaToken = iota
	formulaSpace
	formulaGroupOpen
	formulaGroupClose
	formulaControl
	formulaScript
	formulaMathDelimiter
	formulaUnsupported
	formulaComment
	formulaBracket
	formulaControlCharacter
)

// Syntax boundaries precede Unicode segmentation: a Prepend character must not
// absorb a brace or command into its display cluster and hide that syntax.

// errMathDelimiter refuses a nested display or inline delimiter: the formula's own
// delimiters belong to the document that embeds it.
var errMathDelimiter = errors.New("source must not contain math delimiters")

func classifyFormulaRune(value rune) formulaToken {
	if isFormulaSpace(value) {
		return formulaSpace
	}
	if unicode.IsControl(value) {
		return formulaControlCharacter
	}
	switch value {
	case '{':
		return formulaGroupOpen
	case '}':
		return formulaGroupClose
	case '\\':
		return formulaControl
	case '^', '_':
		return formulaScript
	case '$':
		return formulaMathDelimiter
	case '#', '&':
		return formulaUnsupported
	case '%':
		return formulaComment
	case '[', ']':
		return formulaBracket
	default:
		return formulaLiteral
	}
}

// Parsing produces the terminal box directly, so command arity, text whitespace
// and script attachment each have one owner. No Go literal scanner or global
// diagnostic writer participates in the expression grammar.
type formulaParser struct {
	source string
	at     int
	depth  int
	look   Look
}

type formulaMode uint8

const (
	mathMode formulaMode = iota
	textMode
	operatorMode
)

type formulaContext struct {
	cell grid.Style
	mode formulaMode
	// script drops the spaces TeX reserves for unscripted lists.
	script bool
}

func render(source string, look Look) (box, error) {
	if !utf8.ValidString(source) {
		return box{}, &formulaError{message: "source is not valid UTF-8"}
	}
	parser := formulaParser{source: source, look: look}
	result, err := parser.sequence(0, formulaContext{cell: look.Text})
	if err != nil {
		return box{}, &formulaError{message: err.Error()}
	}
	return result.box, nil
}

// sequence reads a math list into one ordinary atom. Every atom keeps its own
// class until the list is set, so spacing is decided once for the whole list.
func (p *formulaParser) sequence(closing byte, context formulaContext) (item, error) {
	if p.depth >= maxFormulaDepth {
		return item{}, fmt.Errorf("formula nesting exceeds %d groups", maxFormulaDepth)
	}
	p.depth++
	defer func() { p.depth-- }()
	var atoms list
	for {
		p.skipTrivia(context.mode)
		if p.at == len(p.source) {
			if closing != 0 {
				return item{}, errors.New("source has an unclosed group")
			}
			return atoms.set(context.script), nil
		}
		if closing != 0 && p.source[p.at] == closing {
			p.at++
			return atoms.set(context.script), nil
		}
		next, err := p.atom(context)
		if err != nil {
			return item{}, err
		}
		if next.class != glue && context.mode != textMode {
			next, err = p.scripts(next, context)
			if err != nil {
				return item{}, err
			}
		}
		atoms.add(next)
	}
}

func (p *formulaParser) atom(context formulaContext) (item, error) {
	if p.at == len(p.source) {
		return item{}, errors.New("missing formula atom")
	}
	value, size := utf8.DecodeRuneInString(p.source[p.at:])
	p.at += size
	switch classifyFormulaRune(value) {
	case formulaGroupOpen:
		return p.sequence('}', context)
	case formulaGroupClose:
		return item{}, errors.New("source has an unmatched closing brace")
	case formulaControl:
		return p.control(context)
	case formulaScript:
		if context.mode == textMode {
			return item{}, errors.New("scripts require a mathematical argument")
		}
		return item{}, errors.New("script has no base or atom")
	case formulaMathDelimiter:
		return item{}, errMathDelimiter
	case formulaUnsupported, formulaComment:
		return item{}, fmt.Errorf("unsupported formula character %q", value)
	case formulaSpace:
		return glueItem(1), nil
	case formulaControlCharacter:
		return item{}, fmt.Errorf("source contains control character %U", value)
	default:
		return p.literal(size, context), nil
	}
}

// literal reads one grapheme, since each is its own atom with its own class. A
// grapheme stops at formula syntax so a Prepend character cannot hide a brace.
func (p *formulaParser) literal(size int, context formulaContext) item {
	start := p.at - size
	end := start + text.NextCluster(p.source[start:], 0)
	for p.at < end {
		value, width := utf8.DecodeRuneInString(p.source[p.at:end])
		if classifyFormulaRune(value) != formulaLiteral {
			break
		}
		p.at += width
	}
	name := p.source[start:p.at]
	return symbolItem(context.mode.glyph(name, name, p.look.Glyphs.Plain), context.mode.class(name), false, context.cell)
}

func isFormulaSpace(value rune) bool {
	return value == ' ' || value == '\t' || value == '\r' || value == '\n'
}

func (p *formulaParser) skipTrivia(mode formulaMode) {
	for p.at < len(p.source) {
		value := p.source[p.at]
		kind := classifyFormulaRune(rune(value))
		if kind == formulaComment {
			lineEnd := strings.IndexByte(p.source[p.at:], '\n')
			if lineEnd < 0 {
				p.at = len(p.source)
				return
			}
			p.at += lineEnd + 1
			continue
		}
		if mode == textMode || kind != formulaSpace {
			return
		}
		p.at++
	}
}

func (p *formulaParser) scripts(base item, context formulaContext) (item, error) {
	var upper, lower box
	hasUpper, hasLower := false, false
	for {
		p.skipTrivia(context.mode)
		if p.at == len(p.source) {
			break
		}
		switch p.source[p.at] {
		case '^':
			if hasUpper {
				return item{}, errors.New("base has two superscripts")
			}
			hasUpper = true
			value, err := p.scriptAtom(context)
			if err != nil {
				return item{}, err
			}
			upper = value
		case '_':
			if hasLower {
				return item{}, errors.New("base has two subscripts")
			}
			hasLower = true
			value, err := p.scriptAtom(context)
			if err != nil {
				return item{}, err
			}
			lower = value
		default:
			return withScripts(base, upper, lower), nil
		}
	}
	return withScripts(base, upper, lower), nil
}

// withScripts keeps the base's class, as a scripted operator still spaces as
// an operator, but its right edge is now the scripts rather than its glyph.
func withScripts(base item, upper, lower box) item {
	if upper.empty() && lower.empty() {
		return base
	}
	base.box = scripted(base.box, upper, lower)
	base.trailing = blank
	return base
}

func (p *formulaParser) scriptAtom(context formulaContext) (box, error) {
	p.at++
	p.skipTrivia(mathMode)
	context.script = true
	// Glue in a script position is an empty script, as {} would be.
	value, err := p.atom(context)
	return value.box, err
}

func (p *formulaParser) argument(context formulaContext) (item, error) {
	p.skipTrivia(mathMode)
	if p.at == len(p.source) || p.source[p.at] != '{' {
		return item{}, errors.New("control sequence needs a braced argument")
	}
	p.at++
	return p.sequence('}', context)
}

func (p *formulaParser) pair(context formulaContext) (item, item, error) {
	first, err := p.argument(context)
	if err != nil {
		return item{}, item{}, err
	}
	second, err := p.argument(context)
	return first, second, err
}
