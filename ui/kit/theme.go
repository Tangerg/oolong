package kit

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
)

// ThemeRoles lists the roles once for [Theme] and [ThemeOverride].
type ThemeRoles[Style, Overlay, Marks any] struct {
	Text    Style
	Muted   Style
	Subtle  Style
	Strong  Style
	Heading Style

	Accent  Style
	Success Style
	Warning Style
	Danger  Style
	Info    Style

	Border    Style
	Divider   Style
	Selection Style
	Surface   Style
	Sunken    Style

	Added   Style
	Removed Style
	Context Style

	// Scrim dims what is behind a layer. It is not a style, because it mixes with what is
	// there.
	Scrim Overlay

	// Glyphs draws lines, marks and bars.
	Glyphs Marks
}

// Theme is a style for each role and the glyphs. The zero value uses the terminal's colors
// and draws no lines or marks.
type Theme ThemeRoles[grid.Style, Scrim, Glyphs]

// ThemeOverride replaces the roles that are not nil. A pointer to a zero value restores the
// terminal's default.
type ThemeOverride ThemeRoles[*grid.Style, *Scrim, *Glyphs]

// Scrim is a color mixed over a region. The zero value changes nothing.
type Scrim struct {
	// Color is mixed in with Opacity, from 0 for nothing to 1 for the color alone.
	Color   grid.Color
	Opacity float64
}

func (s Scrim) Over(v grid.View) { v.Blend(v.Bounds(), s.Color, s.Opacity) }

// Look returns the look for the controls of package base.
func (t Theme) Look() base.Look {
	return base.Look{
		Ellipsis:  t.Glyphs.Ellipsis,
		Text:      t.Text,
		Label:     t.Strong,
		Subtle:    t.Subtle,
		Selection: t.Selection,
		Accent:    t.Accent,
		Danger:    t.Danger,
		Taken:     t.Glyphs.Taken,
		Free:      t.Glyphs.Free,
		Expanded:  t.Glyphs.Expanded,
		Collapsed: t.Glyphs.Collapsed,
	}
}

// Suited returns a theme that fits the terminal: neutral colors mixed from its foreground
// and background, accents from [Dark] or [Light] by the background, and glyphs for the
// locale. Text keeps the terminal's foreground. If either color is unknown, it returns Dark
// or Light unchanged.
func Suited(ground grid.Ground, locale string) Theme {
	theme := Dark(GlyphsFor(locale))
	if ground.Light() {
		theme = Light(GlyphsFor(locale))
	}
	if ground.FG.Default() || ground.BG.Default() {
		return theme
	}
	return theme.suited(ground)
}

const (
	terminalSubtleContrast    = 0.30
	terminalMutedContrast     = 0.44
	terminalBorderContrast    = 0.16
	terminalSurfaceContrast   = 0.04
	terminalSunkenContrast    = 0.08
	terminalSelectionContrast = 0.18
	terminalAddedContrast     = 0.18
	terminalRemovedContrast   = 0.18
	terminalScrimOpacity      = 0.55
)

// suited leaves the text without a color, so that it follows a change of the terminal's
// colors.
func (t Theme) suited(g grid.Ground) Theme {
	t.Text.FG = grid.Color{}
	t.Strong.FG = grid.Color{}
	t.Heading.FG = grid.Color{}

	t.Subtle.FG = g.BG.Blend(g.FG, terminalSubtleContrast)
	t.Muted.FG = g.BG.Blend(g.FG, terminalMutedContrast)
	t.Context.FG = t.Muted.FG
	t.Border.FG = g.BG.Blend(g.FG, terminalBorderContrast)
	t.Divider.FG = t.Border.FG
	t.Surface.BG = g.BG.Blend(g.FG, terminalSurfaceContrast)
	t.Sunken.BG = g.BG.Blend(g.FG, terminalSunkenContrast)
	t.Selection.BG = g.BG.Blend(g.FG, terminalSelectionContrast)
	t.Added.BG = g.BG.Blend(t.Success.FG, terminalAddedContrast)
	t.Removed.BG = g.BG.Blend(t.Danger.FG, terminalRemovedContrast)
	t.Scrim = Scrim{Color: g.BG, Opacity: terminalScrimOpacity}
	return t
}

type themePalette struct {
	text, muted, subtle, accent grid.Color
	green, amber, red, cyan     grid.Color
	line, surface, sunken       grid.Color
	selected, addedBG, goneBG   grid.Color
	scrim                       Scrim
}

func (p themePalette) theme(glyphs Glyphs) Theme {
	return Theme{
		Text:      grid.Style{FG: p.text},
		Muted:     grid.Style{FG: p.muted},
		Subtle:    grid.Style{FG: p.subtle},
		Strong:    grid.Style{FG: p.text, Attr: grid.Bold},
		Heading:   grid.Style{FG: p.text, Attr: grid.Bold},
		Accent:    grid.Style{FG: p.accent},
		Success:   grid.Style{FG: p.green},
		Warning:   grid.Style{FG: p.amber},
		Danger:    grid.Style{FG: p.red},
		Info:      grid.Style{FG: p.cyan},
		Border:    grid.Style{FG: p.line},
		Divider:   grid.Style{FG: p.line},
		Selection: grid.Style{BG: p.selected},
		Surface:   grid.Style{BG: p.surface},
		Sunken:    grid.Style{BG: p.sunken},
		Added:     grid.Style{FG: p.green, BG: p.addedBG},
		Removed:   grid.Style{FG: p.red, BG: p.goneBG},
		Context:   grid.Style{FG: p.muted},
		Scrim:     p.scrim,
		Glyphs:    glyphs,
	}
}

// Dark is the default theme, with neutral surfaces and a few bright accents.
//
//nolint:dupl // Dark and Light list the same fields with different colors.
func Dark(glyphs Glyphs) Theme {
	return themePalette{
		text:     grid.RGBColor(0xE1, 0xE1, 0xE1),
		muted:    grid.RGBColor(0x6C, 0x6C, 0x6C),
		subtle:   grid.RGBColor(0x58, 0x58, 0x58),
		accent:   grid.RGBColor(0x7A, 0xA2, 0xF7),
		green:    grid.RGBColor(0x9E, 0xCE, 0x6A),
		amber:    grid.RGBColor(0xE0, 0xAF, 0x68),
		red:      grid.RGBColor(0xF7, 0x76, 0x8E),
		cyan:     grid.RGBColor(0x7D, 0xCF, 0xFF),
		line:     grid.RGBColor(0x32, 0x32, 0x37),
		surface:  grid.RGBColor(0x14, 0x14, 0x14),
		sunken:   grid.RGBColor(0x1C, 0x1C, 0x1C),
		selected: grid.RGBColor(0x36, 0x36, 0x36),
		addedBG:  grid.RGBColor(0x06, 0x38, 0x06),
		goneBG:   grid.RGBColor(0x42, 0x0E, 0x14),
		scrim:    Scrim{Color: grid.RGBColor(0, 0, 0), Opacity: 0.5},
	}.theme(glyphs)
}

// Light is the theme for a light background.
//
//nolint:dupl // Dark and Light list the same fields with different colors.
func Light(glyphs Glyphs) Theme {
	return themePalette{
		text:     grid.RGBColor(0x26, 0x26, 0x26),
		muted:    grid.RGBColor(0x76, 0x76, 0x76),
		subtle:   grid.RGBColor(0xA5, 0xA5, 0xA5),
		accent:   grid.RGBColor(0x2F, 0x64, 0xD2),
		green:    grid.RGBColor(0x37, 0x8E, 0x23),
		amber:    grid.RGBColor(0xA2, 0x76, 0x12),
		red:      grid.RGBColor(0xCD, 0x30, 0x48),
		cyan:     grid.RGBColor(0x00, 0x82, 0xAA),
		line:     grid.RGBColor(0xC8, 0xC8, 0xCD),
		surface:  grid.RGBColor(0xEE, 0xEE, 0xEE),
		sunken:   grid.RGBColor(0xE4, 0xE4, 0xE4),
		selected: grid.RGBColor(0xC6, 0xC6, 0xC6),
		addedBG:  grid.RGBColor(0xDA, 0xF2, 0xDC),
		goneBG:   grid.RGBColor(0xF5, 0xDA, 0xDE),
		scrim:    Scrim{Color: grid.RGBColor(0, 0, 0), Opacity: 0.5},
	}.theme(glyphs)
}
