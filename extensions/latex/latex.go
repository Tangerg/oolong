// Package latex renders mathematics as immutable terminal [Formula] rows for drawing,
// selection and search. Untrusted unsupported input stays readable with an error.
// TeX document features, inclusion, macro definitions and command execution are outside
// its contract. Public values expose terminal text rather than parser objects.
package latex

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Delimiter keeps separate ends and a repeatable middle to group tall formulas.
type Delimiter struct {
	Single, Top, Middle, Bottom string
}

// Glyphs stays separate from Look because terminal repertoire and application colour
// vary independently. Zero fields use Unicode; Plain also spells named symbols
// in ASCII.
type Glyphs struct {
	Horizontal string
	Radical    string
	// Vertical raises the radical sign beside a radicand taller than one row, so
	// the rule over the radicand still meets its sign.
	Vertical string
	Ellipsis string
	Left     Delimiter
	Right    Delimiter
	Plain    bool
}

func Unicode() Glyphs {
	return Glyphs{
		Horizontal: "─",
		Radical:    "√",
		Vertical:   "│",
		Ellipsis:   "…",
		Left: Delimiter{
			Single: "(", Top: "⎛", Middle: "⎜", Bottom: "⎝",
		},
		Right: Delimiter{
			Single: ")", Top: "⎞", Middle: "⎟", Bottom: "⎠",
		},
	}
}

// ASCII output spells named symbols because replacing only the structural glyphs
// would still leave a formula dependent on Unicode support.
func ASCII() Glyphs {
	return Glyphs{
		Horizontal: "-",
		Radical:    "sqrt",
		Vertical:   "|",
		Ellipsis:   "...",
		Left: Delimiter{
			Single: "(", Top: "/", Middle: "|", Bottom: "\\",
		},
		Right: Delimiter{
			Single: ")", Top: "\\", Middle: "|", Bottom: "/",
		},
		Plain: true,
	}
}

// GlyphsFor uses the transport-resolved locale because the transport owns the terminal environment.
// An unspecified locale keeps Unicode; an explicit non-UTF encoding selects ASCII.
func GlyphsFor(locale string) Glyphs {
	if text.PrefersUnicode(locale) {
		return Unicode()
	}
	return ASCII()
}

func (g Glyphs) normalized() Glyphs {
	base := Unicode()
	if g.Plain {
		base = ASCII()
	}
	g.Horizontal = cmp.Or(g.Horizontal, base.Horizontal)
	g.Radical = cmp.Or(g.Radical, base.Radical)
	g.Vertical = cmp.Or(g.Vertical, base.Vertical)
	g.Ellipsis = cmp.Or(g.Ellipsis, base.Ellipsis)
	g.Left = g.Left.normalized(base.Left)
	g.Right = g.Right.normalized(base.Right)
	return g
}

func (d Delimiter) normalized(base Delimiter) Delimiter {
	d.Single = cmp.Or(d.Single, base.Single)
	d.Top = cmp.Or(d.Top, base.Top)
	d.Middle = cmp.Or(d.Middle, base.Middle)
	d.Bottom = cmp.Or(d.Bottom, base.Bottom)
	return d
}

// Look remains readable without a palette: its zero value uses terminal-default
// styles, Unicode structure and start alignment.
type Look struct {
	Text, Rule, Error grid.Style
	Glyphs            Glyphs
	Align             layout.Align
}

func (l Look) normalized() Look {
	l.Glyphs = l.Glyphs.normalized()
	return l
}

// Formula retains unsupported source with Err because an unfinished streamed
// expression may become valid when its next chunk arrives. Prepared rows are
// immutable so drawing and selection share the same mathematical layout.
type Formula struct {
	source   string
	align    layout.Align
	ellipsis string
	lines    []text.Line
	width    int
	err      error
}

// Render accepts an expression body rather than a TeX document. Bounded parser
// depth keeps untrusted nesting off the goroutine stack. Unsupported constructs
// remain visible through Formula.Err without writing process output.
// Invalid alignment panics before parsing so malformed appearance cannot be
// retained as an apparently valid formula, including an empty one.
func Render(source string, look Look) *Formula {
	if err := look.Align.Validate(); err != nil {
		panic(err)
	}
	look = look.normalized()
	f := &Formula{source: strings.Clone(source), align: look.Align, ellipsis: strings.Clone(look.Glyphs.Ellipsis)}
	if source == "" {
		return f
	}

	// Keep exact source for callers while parsing and fallback share physical line boundaries.
	source = text.NormalizeLineEndings(f.source)
	laidOut, err := render(source, look)
	if err == nil {
		f.lines, f.width, err = laidOut.lines()
	}
	if err != nil {
		f.err = err
		f.lines = sourceLines(source, look.Error)
		for _, line := range f.lines {
			f.width = max(f.width, line.Width())
		}
	}
	return f
}

func (f *Formula) Source() string {
	return f.source
}

func (f *Formula) Err() error {
	return f.err
}

// Lines detaches span storage so callers can compose rows without mutating the formula.
func (f *Formula) Lines() []text.Line {
	return text.CloneLines(f.lines)
}

func (f *Formula) Width() int {
	return f.width
}

// HeightForWidth preserves prepared rows because changing mathematical line breaks
// changes the expression; narrow views therefore clip instead of wrapping.
func (f *Formula) HeightForWidth(int) int {
	return len(f.lines)
}

// Draw consumes prepared rows so it cannot advance parsing or semantic state.
func (f *Formula) Draw(v grid.View) {
	visible := v.Visible()
	if visible.Empty() {
		return
	}
	w, _ := v.Size()
	for y := visible.Min.Y; y < min(visible.Max.Y, len(f.lines)); y++ {
		row := f.projectRow(f.lines[y], w)
		row.Content.Draw(v, row.Offset, y)
	}
}

// Rows preserves the drawn two-dimensional form for selection. Formula.Source
// remains available separately when callers need the original TeX.
func (f *Formula) Rows(width int) []text.Row {
	width = max(width, 1)
	rows := make([]text.Row, len(f.lines))
	for i, line := range f.lines {
		row := f.projectRow(line, width)
		row.Content = slices.Clone(row.Content)
		rows[i] = row
	}
	return rows
}

// projectRow aligns the formula as one block: its rows carry their columns in
// leading space, so an offset taken from each row's own width would shear a
// fraction or radical apart.
func (f *Formula) projectRow(line text.Line, width int) text.Row {
	if f.width > width {
		line = line.Truncate(width, f.ellipsis)
	}
	return text.Row{Content: line, Offset: f.align.Offset(width, f.width)}
}

func sourceLines(source string, style grid.Style) []text.Line {
	parts := strings.Split(source, "\n")
	lines := make([]text.Line, 0, len(parts))
	for _, part := range parts {
		lines = append(lines, text.Of(text.Printable(part), style))
	}
	return lines
}

var (
	_ grid.Drawable = (*Formula)(nil)
	_ error         = (*formulaError)(nil)
)

type formulaError struct{ message string }

func (e *formulaError) Error() string { return "latex: " + e.message }
