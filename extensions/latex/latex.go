// Package latex draws TeX mathematics in rows of text. It knows no documents, macro
// definitions or input files. A formula with an unsupported part is shown as its source,
// together with an error.
package latex

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Delimiter is a bracket. Single is for one row, and Middle is repeated in a higher one.
type Delimiter struct {
	Single, Top, Middle, Bottom string
}

// Glyphs are the characters that a formula is drawn with. An empty field uses the one of
// [Unicode], or that of [ASCII] if Plain is set. Plain also spells symbols in ASCII.
type Glyphs struct {
	Horizontal string
	Radical    string
	// Vertical continues the radical sign beside content of more than one row.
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

// GlyphsFor returns [Unicode] or [ASCII], as [text.PrefersUnicode] decides. An empty locale
// means Unicode.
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

// Look is the appearance of a formula. The zero value uses the terminal's default style and
// the glyphs of [Unicode].
type Look struct {
	Text, Rule, Error grid.Style
	Glyphs            Glyphs
	Align             layout.Align
}

func (l Look) normalized() Look {
	l.Glyphs = l.Glyphs.normalized()
	return l
}

// Formula is a rendered formula, which never changes. If it has an error, its rows show the
// source.
type Formula struct {
	source   string
	align    layout.Align
	ellipsis string
	lines    []text.Line
	width    int
	err      error
}

// Render draws the body of a formula, without delimiters such as $. It always returns a
// Formula, whose Err reports what is not supported. It panics for an invalid alignment.
func Render(source string, look Look) *Formula {
	if err := look.Align.Validate(); err != nil {
		panic(err)
	}
	look = look.normalized()
	f := &Formula{source: strings.Clone(source), align: look.Align, ellipsis: strings.Clone(look.Glyphs.Ellipsis)}
	if source == "" {
		return f
	}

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

// Lines returns a copy.
func (f *Formula) Lines() []text.Line {
	return text.CloneLines(f.lines)
}

func (f *Formula) Width() int {
	return f.width
}

// HeightForWidth ignores the width, because a formula is cut off and never wrapped.
func (f *Formula) HeightForWidth(int) int {
	return len(f.lines)
}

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

// Rows returns what is drawn. The TeX is in [Formula.Source].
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

// projectRow aligns all rows as one block. Aligned by its own width, each row would move by
// itself.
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
