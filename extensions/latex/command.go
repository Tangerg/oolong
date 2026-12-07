package latex

import (
	"errors"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/grid"
)

func (p *formulaParser) control(context formulaContext) (item, error) {
	if p.at == len(p.source) {
		return item{}, errors.New("source ends with an incomplete control sequence")
	}
	start := p.at - 1
	value, width := utf8.DecodeRuneInString(p.source[p.at:])
	if isFormulaSpace(value) {
		p.at += width
		return glueItem(1), nil
	}
	if value == '(' || value == ')' || value == '[' || value == ']' {
		return item{}, errMathDelimiter
	}
	for p.at < len(p.source) && controlLetter(p.source[p.at]) {
		p.at++
	}
	if p.at == start+1 {
		p.at += width
	}
	name := p.source[start:p.at]
	if inner, ok := argumentContext(name); ok {
		inner.cell = context.cell.Merge(inner.cell)
		inner.script = context.script
		if inner.mode == mathMode && context.mode == operatorMode {
			inner.mode = operatorMode
		}
		argument, err := p.argument(inner)
		if name == `\operatorname` {
			argument.class = op
		}
		return argument, err
	}
	return p.command(name, context)
}

func controlLetter(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}

// Structures are ordinary atoms, as in TeX, except \stackrel, which forms a
// relation. Explicit spaces are glue: one column for each of TeX's thin,
// medium and thick spaces, which a terminal cannot tell apart.
func (p *formulaParser) command(name string, context formulaContext) (item, error) {
	switch name {
	case `\frac`, `\dfrac`, `\tfrac`:
		return p.fraction(context)
	case `\binom`:
		return p.binomial(context)
	case `\stackrel`:
		return p.stackedRelation(context)
	case `\sqrt`:
		return p.squareRoot(context)
	case `\overline`:
		content, err := p.argument(context)
		return item{box: overlined(content.box, p.look.Glyphs, p.look.Rule)}, err
	case `\,`, `\:`, `\;`:
		return glueItem(1), nil
	case `\quad`:
		return glueItem(2), nil
	case `\qquad`:
		return glueItem(4), nil
	case `\!`:
		return glueItem(-1), nil
	default:
		return p.namedMacro(name, context)
	}
}

func (p *formulaParser) fraction(context formulaContext) (item, error) {
	numerator, denominator, err := p.pair(context)
	if err != nil {
		return item{}, err
	}
	return item{box: stack(numerator.box, denominator.box, true, p.look.Glyphs, p.look.Rule)}, nil
}

func (p *formulaParser) binomial(context formulaContext) (item, error) {
	top, bottom, err := p.pair(context)
	if err != nil {
		return item{}, err
	}
	pair := stack(top.box, bottom.box, false, p.look.Glyphs, p.look.Rule)
	return item{box: delimited(pair, p.look.Glyphs.Left, p.look.Glyphs.Right, context.cell)}, nil
}

func (p *formulaParser) stackedRelation(context formulaContext) (item, error) {
	above := context
	above.script = true
	annotation, err := p.argument(above)
	if err != nil {
		return item{}, err
	}
	base, err := p.argument(context)
	if err != nil {
		return item{}, err
	}
	return item{box: annotated(base.box, annotation.box), class: rel}, nil
}

func (p *formulaParser) squareRoot(context formulaContext) (item, error) {
	p.skipTrivia(mathMode)
	var index item
	if p.at < len(p.source) && p.source[p.at] == '[' {
		p.at++
		indexContext := context
		indexContext.script = true
		var err error
		index, err = p.sequence(']', indexContext)
		if err != nil {
			return item{}, err
		}
	}
	content, err := p.argument(context)
	if err != nil {
		return item{}, err
	}
	root := item{box: indexed(radical(content.box, p.look.Glyphs, context.cell, p.look.Rule), index.box)}
	if index.empty() {
		// An ASCII radical is spelled, and must not run into a letter before it.
		root.leading, _ = edges(p.look.Glyphs.Radical, true)
	}
	return root, nil
}

func argumentContext(name string) (formulaContext, bool) {
	switch name {
	case `\textbf`:
		return formulaContext{cell: grid.Style{Attr: grid.Bold}, mode: textMode}, true
	case `\textit`:
		return formulaContext{cell: grid.Style{Attr: grid.Italic}, mode: textMode}, true
	case `\texttt`, `\textsf`, `\textcal`, `\textdefault`, `\textbb`, `\textfrak`,
		`\textscr`, `\textregular`:
		return formulaContext{mode: textMode}, true
	case `\operatorname`:
		return formulaContext{mode: operatorMode}, true
	case `\mathbf`:
		return formulaContext{cell: grid.Style{Attr: grid.Bold}, mode: mathMode}, true
	case `\mathit`:
		return formulaContext{cell: grid.Style{Attr: grid.Italic}, mode: mathMode}, true
	case `\mathtt`, `\mathsf`, `\mathcal`, `\mathdefault`, `\mathbb`, `\mathfrak`, `\mathscr`, `\mathregular`:
		return formulaContext{mode: mathMode}, true
	default:
		return formulaContext{}, false
	}
}
