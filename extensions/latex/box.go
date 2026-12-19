package latex

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

// A shared baseline lets independently rendered atoms compose without flattening
// fractions or scripts. above and below are row distances from that baseline.
type box struct {
	width, above, below int
	marks               []mark
}

type mark struct {
	x, y, width int
	value       text.Line
}

func (b *box) empty() bool { return len(b.marks) == 0 }

// Structural glyphs belong to the caller and can contain tabs or controls.
func glyph(value string, style grid.Style) box {
	return atom(text.Of(value, style).ExpandTabs())
}

func atom(line text.Line) box {
	if len(line) == 0 {
		return box{}
	}
	line[0].BreakBefore = true
	w := line.Width()
	return box{width: w, marks: []mark{{value: line, width: w}}}
}

func horizontal(parts ...box) box {
	var out box
	for _, part := range parts {
		out.add(part, out.width, 0)
	}
	return out
}

// A placement owns its bounds. Explicit glue advances the baseline even
// without ink. A filtered glyph cannot introduce a row above or below it.
func (b *box) add(part box, dx, dy int) {
	b.width = max(b.width, dx+part.width)
	if part.empty() {
		return
	}
	b.above = max(b.above, part.above-dy)
	b.below = max(b.below, part.below+dy)
	b.marks = slices.Grow(b.marks, len(part.marks))
	for _, placed := range part.marks {
		placed.x += dx
		placed.y += dy
		b.marks = append(b.marks, placed)
	}
}

func stack(numerator, denominator box, rule bool, glyphs Glyphs, style grid.Style) box {
	width := max(numerator.width, denominator.width)
	if rule {
		width += 2
	}
	// Even an empty numerator or denominator has its own place.
	out := box{width: width, above: 1, below: 1}
	out.add(numerator, (width-numerator.width)/2, -1-numerator.below)
	out.add(denominator, (width-denominator.width)/2, 1+denominator.above)
	if rule {
		out.marks = append(out.marks, mark{
			width: width, value: text.Of(glyphs.Horizontal, style).Fill(width),
		})
	}
	return out
}

// A scripted operator keeps its class. Its right edge now belongs to
// the scripts, even when the base was a spelled name.
func (base item) withScripts(upper, lower box) item {
	if upper.empty() && lower.empty() {
		return base
	}
	x := base.width
	base.add(upper, x, -1-upper.below)
	base.add(lower, x, 1+lower.above)
	base.trailing = blank
	return base
}

// A stacked relation needs its annotation above the relation; a superscript
// would instead change the meaning of the neighboring operand.
func annotated(base, annotation box) box {
	if annotation.empty() {
		return base
	}
	width := max(base.width, annotation.width)
	var out box
	out.add(base, (width-base.width)/2, 0)
	out.add(annotation, (width-annotation.width)/2, -base.above-1-annotation.below)
	return out
}

// A terminal cannot tuck an index into a radical. Placing it before the sign
// keeps a root index distinct from a power of the radicand.
func indexed(root item, index box) item {
	if index.empty() {
		return root
	}
	var out item
	out.add(index, 0, -1-index.below)
	out.add(root.box, index.width, 0)
	return out
}

func overlined(content box, glyphs Glyphs, style grid.Style) box {
	if content.width == 0 {
		return content
	}
	content.above++
	content.marks = append(content.marks, mark{
		y: -content.above, width: content.width, value: text.Of(glyphs.Horizontal, style).Fill(content.width),
	})
	return content
}

func delimited(content box, left, right Delimiter, style grid.Style) box {
	return horizontal(
		delimiter(content.above, content.below, left, style),
		content,
		delimiter(content.above, content.below, right, style),
	)
}

func delimiter(above, below int, glyphs Delimiter, style grid.Style) box {
	if above == 0 && below == 0 {
		return glyph(glyphs.Single, style)
	}
	top := glyph(glyphs.Top, style)
	middle := glyph(glyphs.Middle, style)
	bottom := glyph(glyphs.Bottom, style)
	width := max(top.width, middle.width, bottom.width)
	var out box
	for y := -above; y <= below; y++ {
		part := middle
		switch y {
		case -above:
			part = top
		case below:
			part = bottom
		}
		out.add(part, (width-part.width)/2, y)
	}
	return out
}

// A radical sign rises to the top of its content. The overline sits
// one row higher. The displayed sign also determines whether the radical
// starts with a word that needs separating from the previous operand.
func radical(content box, glyphs Glyphs, textStyle, ruleStyle grid.Style) item {
	shown := text.Of(glyphs.Radical, textStyle).ExpandTabs()
	leading, _ := edges(shown.String(), true)
	sign := atom(shown)
	if content.above > 0 {
		stroke := glyph(glyphs.Vertical, textStyle)
		width := max(sign.width, stroke.width)
		if width > sign.width {
			leading = blank
		}
		var tall box
		tall.add(sign, width-sign.width, 0)
		for y := -content.above; y < 0; y++ {
			tall.add(stroke, width-stroke.width, y)
		}
		sign = tall
	}
	return item{box: horizontal(sign, overlined(content, glyphs, ruleStyle)), leading: leading}
}

// Horizontal composition appends left to right. Stacking, scripts and
// annotations place their children on disjoint rows or after the base,
// so each row is already in column order.
func (b *box) lines() ([]text.Line, int, error) {
	if len(b.marks) == 0 {
		return nil, 0, nil
	}
	type row struct{ capacity, end int }
	rows := make([]row, b.above+b.below+1)
	// Each mark away from column zero may need one extra span of padding.
	for _, m := range b.marks {
		r := &rows[m.y+b.above]
		r.capacity += len(m.value)
		if m.x > 0 {
			r.capacity++
		}
	}
	lines := make([]text.Line, len(rows))
	width := 0
	for _, m := range b.marks {
		y := m.y + b.above
		r := &rows[y]
		gap := m.x - r.end
		if gap < 0 {
			return nil, 0, &formulaError{message: "formula atoms overlap in terminal columns"}
		}
		r.end = m.x + m.width
		width = max(width, r.end)
		if r.capacity == len(m.value) {
			lines[y] = m.value
			continue
		}
		line := lines[y]
		if line == nil {
			line = make(text.Line, 0, r.capacity)
		}
		if gap > 0 {
			line = append(line, text.Span{Text: strings.Repeat(" ", gap), BreakBefore: true})
		}
		lines[y] = append(line, m.value...)
	}
	return lines, width, nil
}
