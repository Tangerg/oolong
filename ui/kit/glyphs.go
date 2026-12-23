package kit

import "github.com/Tangerg/oolong/ui/core/text"

// Glyphs are the characters that a [Theme] draws lines, marks and bars with. The zero value
// draws nothing. Use [Unicode], [ASCII], or [GlyphsFor] for a locale, because a terminal
// cannot be asked what it can show.
type Glyphs struct {
	Horizontal, Vertical                       CellGlyph
	TopLeft, TopRight, BottomLeft, BottomRight CellGlyph
	RoundTopLeft, RoundTopRight                CellGlyph
	RoundBottomLeft, RoundBottomRight          CellGlyph

	// Rule is repeated across a row and may be several columns wide.
	Rule           string
	Ellipsis       string
	Bullet, Marker string
	// A row leaves room for the wider of Taken and Free, so that its label does not move.
	Taken, Free              string
	ScrollTrack, ScrollThumb CellGlyph
	SliderTrack, SliderThumb CellGlyph
	BarFull, BarEmpty        CellGlyph
	// BarSteps are the partly filled cells of a bar, each an eighth wider. The zero value
	// moves a bar by whole cells.
	BarSteps [7]CellGlyph
	// Sparkline are the heights of a sample, each an eighth taller.
	Sparkline [8]CellGlyph
	// A row leaves room for the wider of Expanded and Collapsed, so that its label does not
	// move.
	Expanded, Collapsed   string
	Ascending, Descending string
	// Spinner has one frame per character.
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

// ASCII is for terminals and files that cannot show Unicode. Its marks can have other
// widths than those of [Unicode].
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

// GlyphsFor returns [Unicode] or [ASCII], as [text.PrefersUnicode] decides. An empty locale
// means Unicode.
func GlyphsFor(locale string) Glyphs {
	if text.PrefersUnicode(locale) {
		return Unicode()
	}
	return ASCII()
}

// Prompt returns Marker and a space, or nothing without a marker.
func (g Glyphs) Prompt() string {
	if g.Marker == "" {
		return ""
	}
	return g.Marker + " "
}

// Border is the lines of a frame, each one cell wide. The zero value draws none.
type Border struct {
	Top, Bottom, Left, Right CellGlyph
	TopLeft, TopRight        CellGlyph
	BottomLeft, BottomRight  CellGlyph
}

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

// NoBorder is a Border for [Frame] without lines and labels. The surface and the padding
// stay.
func NoBorder(Glyphs) Border { return Border{} }
