package kit

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
)

// ThemeRoles names the roles shared by [Theme] and [ThemeOverride]. Style represents
// a text or surface style, Overlay the scrim and Marks the glyphs.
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

	// Scrim is what a layer paints over what it covers, so the eye goes to the layer
	// and it is obvious that what is behind it is not the thing to act on.
	//
	// It is the one entry that is not a style, because receding is not a colour: it
	// is mixing with whatever is already there. A style could only have set one
	// colour over everything, which erases the interface underneath instead of
	// dimming it.
	Scrim Overlay

	// Glyphs draws the furniture: borders, markers, bars and the signs that text was
	// cut.
	Glyphs Marks
}

// Theme is everything an interface is drawn with: a style for each role and the
// characters of its furniture. Each style carries colour and attributes together, so
// a heading can specify bold as part of its role.
//
// The zero value uses terminal default colours and draws no furniture.
type Theme ThemeRoles[grid.Style, Scrim, Glyphs]

// ThemeOverride selects the roles a scope replaces. A pointer to a zero style
// selects terminal defaults. [ThemeScope.With] copies each supplied value.
type ThemeOverride ThemeRoles[*grid.Style, *Scrim, *Glyphs]

// Scrim is a translucent sheet of colour, painted over a region to make it recede.
//
// The zero value covers nothing, so a widget that was given no theme dims nothing —
// which is the right answer, because dimming toward a colour nobody chose is a
// guess about what the interface looks like.
type Scrim struct {
	// Color is what the sheet is made of, and Opacity how much of it shows, from 0
	// for nothing to 1 for paint.
	Color   grid.Color
	Opacity float64
}

// Over delegates terminal-default colour resolution to grid.View.Blend so floating
// widgets cannot invent conflicting interpretations of the terminal's palette.
func (s Scrim) Over(v grid.View) { v.Blend(v.Bounds(), s.Color, s.Opacity) }

// Look is what a base widget that draws itself is dressed with — see [base.Look].
//
// It is here rather than in each widget that needs one because it is one mapping:
// the answer is a heading, a label is strong, a hint is subtle, the row under the
// keyboard is the selection. A second copy of it somewhere else would be a second
// place for a form and the editor inside it to disagree about what a placeholder
// looks like.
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

// Suited returns a theme fitted to the surrounding terminal: its colours, and the
// glyphs its locale can show; see [GlyphsFor].
//
// The terminal's own foreground remains the body colour. Neutral structure is
// mixed from the terminal's foreground and background, so panes remain part of the
// user's terminal rather than looking like a fixed rectangle laid over it. Accent
// and outcome colours come from [Dark] or [Light], selected by the background.
//
// Both colours are needed to fit a theme. If either is unknown, Suited returns the
// corresponding built-in theme unchanged; guessing a missing colour can erase text.
func Suited(ground grid.Ground, locale string) Theme {
	base := Dark(GlyphsFor(locale))
	if ground.Light() {
		base = Light(GlyphsFor(locale))
	}
	if ground.FG.Default() || ground.BG.Default() {
		return base
	}
	return base.suited(ground)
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

// Unset foregrounds let body text follow terminal recolouring during a session.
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

// themePalette is the raw colour vocabulary shared by the built-in themes. Turning
// it into semantic styles is one mapping: dark and light differ in colours, not in
// what a border, selection or outcome means.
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

// Dark is the default theme: neutral charcoal surfaces with bright accents used
// sparingly. Keeping the foundation achromatic lets status colours carry meaning
// without tinting every piece of surrounding chrome.
//
//nolint:dupl // Dark and Light are parallel palette data; extracting field assignment would hide the complete palette each function audits.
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

// Light turns the same hierarchy over for a light background. Its accents are
// deepened rather than merely reused so their contrast and relative emphasis stay
// aligned with the dark theme.
//
//nolint:dupl // Dark and Light are parallel palette data; extracting field assignment would hide the complete palette each function audits.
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
