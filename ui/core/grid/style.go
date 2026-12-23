package grid

type Attr uint8

const (
	Bold Attr = 1 << iota
	Dim
	Italic
	Underline
	Reverse
	Strike
)

func (a Attr) Has(want Attr) bool { return a&want == want }

// Style is how a cell looks. The zero value is the terminal's default.
type Style struct {
	FG, BG Color
	Attr   Attr
}

// Merge lays over on top of s. A color that over leaves at the default is inherited,
// and attributes add up.
func (s Style) Merge(over Style) Style {
	out := s
	if !over.FG.Default() {
		out.FG = over.FG
	}
	if !over.BG.Default() {
		out.BG = over.BG
	}
	out.Attr |= over.Attr
	return out
}

// Ground is the terminal's own colors, where it reported them.
type Ground struct{ FG, BG Color }

// Light reports whether the terminal's background is known to be light.
func (g Ground) Light() bool { return !g.BG.Default() && !g.BG.RGB().Dark() }

// Resolve replaces default colors with the terminal's, where they are known. It
// leaves [Reverse] alone: the terminal swaps the colors when it draws.
func (g Ground) Resolve(s Style) Style {
	if s.FG.Default() {
		s.FG = g.FG
	}
	if s.BG.Default() {
		s.BG = g.BG
	}
	return s
}
