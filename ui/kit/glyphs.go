package kit

import "github.com/Tangerg/oolong/ui/core/text"

// Glyphs are the characters a [Theme] draws its furniture with.
//
// A terminal in a locale that is not UTF-8 shows a box-drawing character as mojibake,
// and there is no way to ask it, so the answer is the locale — a fact about the
// environment and therefore an argument. Gathering them is what makes one answer
// possible: scattered through the widgets, each would need its own fallback.
//
// The zero value draws nothing, which is not useful: [Unicode] and [ASCII] are the two
// sets, and [GlyphsFor] picks between them. A set is an immutable, comparable value.
type Glyphs struct {
	Horizontal, Vertical                       CellGlyph
	TopLeft, TopRight, BottomLeft, BottomRight CellGlyph
	RoundTopLeft, RoundTopRight                CellGlyph
	RoundBottomLeft, RoundBottomRight          CellGlyph

	// Rule repeats across a row and may span several columns; border cells cannot.
	Rule           string
	Ellipsis       string
	Bullet, Marker string
	// Choice rows reserve the wider of Taken and Free so changing an answer cannot
	// move its label.
	Taken, Free              string
	ScrollTrack, ScrollThumb CellGlyph
	// SliderTrack is the line a bounded value moves over and SliderThumb is its current
	// position. They are separate from a scrollbar because one is a control and the
	// other reports a viewport.
	SliderTrack, SliderThumb CellGlyph
	BarFull, BarEmpty        CellGlyph
	// BarSteps are the partly filled cells of a bar, an eighth wider each. The zero
	// value moves a bar by whole cells.
	BarSteps [7]CellGlyph
	// Sparkline are the heights of a sample, an eighth of a cell taller each.
	Sparkline [8]CellGlyph
	// Branches and leaves reserve the wider of Expanded and Collapsed so opening
	// a branch cannot move its label.
	Expanded, Collapsed   string
	Ascending, Descending string
	// Spinner holds one frame per character, in the order they follow each other.
	Spinner string
}

func Unicode() Glyphs {
	return Glyphs{
		Horizontal: mustCellGlyph("─"), Vertical: mustCellGlyph("│"),
		TopLeft: mustCellGlyph("┌"), TopRight: mustCellGlyph("┐"), BottomLeft: mustCellGlyph("└"), BottomRight: mustCellGlyph("┘"),
		RoundTopLeft: mustCellGlyph("╭"), RoundTopRight: mustCellGlyph("╮"),
		RoundBottomLeft: mustCellGlyph("╰"), RoundBottomRight: mustCellGlyph("╯"),
		Rule:        "─",
		Ellipsis:    "…",
		Bullet:      "•",
		Marker:      "❯",
		Taken:       "●",
		Free:        "○",
		ScrollTrack: mustCellGlyph("│"), ScrollThumb: mustCellGlyph("█"),
		SliderTrack: mustCellGlyph("─"), SliderThumb: mustCellGlyph("●"),
		BarFull: mustCellGlyph("█"), BarEmpty: mustCellGlyph("░"),
		BarSteps:  [7]CellGlyph(mustCellGlyphs("▏", "▎", "▍", "▌", "▋", "▊", "▉")),
		Sparkline: [8]CellGlyph(mustCellGlyphs("▁", "▂", "▃", "▄", "▅", "▆", "▇", "█")),
		Expanded:  "▾",
		Collapsed: "▸",
		Ascending: "↑", Descending: "↓",
		Spinner: "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏",
	}
}

// ASCII is the set for a terminal that cannot, and for output that is going somewhere
// other than a terminal at all.
//
// It is not a transliteration of the other set. A rounded corner has no ASCII
// equivalent and is drawn square; an ellipsis is three stops, which is wider, and the
// widgets that use it measure rather than assume. The point is that it is readable,
// not that it looks the same.
func ASCII() Glyphs {
	return Glyphs{
		Horizontal: mustCellGlyph("-"), Vertical: mustCellGlyph("|"),
		TopLeft: mustCellGlyph("+"), TopRight: mustCellGlyph("+"), BottomLeft: mustCellGlyph("+"), BottomRight: mustCellGlyph("+"),
		RoundTopLeft: mustCellGlyph("+"), RoundTopRight: mustCellGlyph("+"),
		RoundBottomLeft: mustCellGlyph("+"), RoundBottomRight: mustCellGlyph("+"),
		Rule:        "-",
		Ellipsis:    "...",
		Bullet:      "*",
		Marker:      ">",
		Taken:       "x",
		Free:        "-",
		ScrollTrack: mustCellGlyph("|"), ScrollThumb: mustCellGlyph("#"),
		SliderTrack: mustCellGlyph("-"), SliderThumb: mustCellGlyph("O"),
		BarFull: mustCellGlyph("#"), BarEmpty: mustCellGlyph("-"),
		Sparkline: [8]CellGlyph(mustCellGlyphs(".", ":", "-", "=", "+", "*", "#", "@")),
		Expanded:  "-", Collapsed: "+",
		Ascending: "^", Descending: "v",
		Spinner: ".oOo",
	}
}

// GlyphsFor uses [text.PrefersUnicode] on the locale supplied by the host.
// An unspecified locale uses Unicode.
func GlyphsFor(locale string) Glyphs {
	if text.PrefersUnicode(locale) {
		return Unicode()
	}
	return ASCII()
}

// Prompt is Marker and the space that parts it from text, for an input line or the
// current row of a list. A set without a marker has no prompt.
func (g Glyphs) Prompt() string {
	if g.Marker == "" {
		return ""
	}
	return g.Marker + " "
}

// Border reserves one cell per edge, so every mark must satisfy [CellGlyph]'s
// geometry contract. The zero value draws no lines.
type Border struct {
	Top, Bottom, Left, Right CellGlyph
	TopLeft, TopRight        CellGlyph
	BottomLeft, BottomRight  CellGlyph
}

// Rounded and Square are the two line styles worth having, drawn with these glyphs.
// Rounded reads as a panel and Square as a table; anything heavier competes with the
// content.
func (g Glyphs) Rounded() Border {
	return Border{
		Top: g.Horizontal, Bottom: g.Horizontal, Left: g.Vertical, Right: g.Vertical,
		TopLeft: g.RoundTopLeft, TopRight: g.RoundTopRight,
		BottomLeft: g.RoundBottomLeft, BottomRight: g.RoundBottomRight,
	}
}

func (g Glyphs) Square() Border {
	return Border{
		Top: g.Horizontal, Bottom: g.Horizontal, Left: g.Vertical, Right: g.Vertical,
		TopLeft: g.TopLeft, TopRight: g.TopRight,
		BottomLeft: g.BottomLeft, BottomRight: g.BottomRight,
	}
}

func (b Border) drawn() bool { return b != Border{} }

// There is no package-level rounded or square border, on purpose. One would be built
// from the glyphs this machine happens to be able to draw, and would be the wrong
// answer everywhere else — see [GlyphsFor]. A [Frame] says which lines it wants and
// its theme supplies them.

// NoBorder is a [Frame.Border] without lines or labels. The box keeps its surface
// and its padding.
func NoBorder(Glyphs) Border { return Border{} }
