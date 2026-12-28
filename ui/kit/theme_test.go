package kit_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestBuiltInThemePalettes(t *testing.T) {
	tests := []struct {
		name string
		got  kit.Theme
		want kit.Theme
	}{
		{
			name: "dark",
			got:  kit.Dark(kit.Glyphs{}),
			want: palette{
				text:     rgb(0xE1, 0xE1, 0xE1),
				muted:    rgb(0x6C, 0x6C, 0x6C),
				subtle:   rgb(0x58, 0x58, 0x58),
				accent:   rgb(0x7A, 0xA2, 0xF7),
				success:  rgb(0x9E, 0xCE, 0x6A),
				warning:  rgb(0xE0, 0xAF, 0x68),
				danger:   rgb(0xF7, 0x76, 0x8E),
				info:     rgb(0x7D, 0xCF, 0xFF),
				line:     rgb(0x32, 0x32, 0x37),
				surface:  rgb(0x14, 0x14, 0x14),
				sunken:   rgb(0x1C, 0x1C, 0x1C),
				selected: rgb(0x36, 0x36, 0x36),
				added:    rgb(0x06, 0x38, 0x06),
				removed:  rgb(0x42, 0x0E, 0x14),
			}.theme(),
		},
		{
			name: "light",
			got:  kit.Light(kit.Glyphs{}),
			want: palette{
				text:     rgb(0x26, 0x26, 0x26),
				muted:    rgb(0x76, 0x76, 0x76),
				subtle:   rgb(0xA5, 0xA5, 0xA5),
				accent:   rgb(0x2F, 0x64, 0xD2),
				success:  rgb(0x37, 0x8E, 0x23),
				warning:  rgb(0xA2, 0x76, 0x12),
				danger:   rgb(0xCD, 0x30, 0x48),
				info:     rgb(0x00, 0x82, 0xAA),
				line:     rgb(0xC8, 0xC8, 0xCD),
				surface:  rgb(0xEE, 0xEE, 0xEE),
				sunken:   rgb(0xE4, 0xE4, 0xE4),
				selected: rgb(0xC6, 0xC6, 0xC6),
				added:    rgb(0xDA, 0xF2, 0xDC),
				removed:  rgb(0xF5, 0xDA, 0xDE),
			}.theme(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("theme = %#v, want %#v", tt.got, tt.want)
			}
		})
	}
}

func TestSuitedThemeUsesTerminalNeutrals(t *testing.T) {
	ground := grid.Ground{
		FG: rgb(0xE8, 0xDC, 0xC8),
		BG: rgb(0x18, 0x20, 0x28),
	}
	got := kit.Suited(ground, "C")
	dark := kit.Dark(kit.Glyphs{})

	if !got.Text.FG.Default() || !got.Strong.FG.Default() || !got.Heading.FG.Default() {
		t.Error("body roles override the terminal foreground")
	}
	if got.Muted.FG != ground.BG.Blend(ground.FG, 0.44) {
		t.Errorf("muted foreground = %#v", got.Muted.FG)
	}
	if got.Subtle.FG != ground.BG.Blend(ground.FG, 0.30) {
		t.Errorf("subtle foreground = %#v", got.Subtle.FG)
	}
	if got.Border.FG != ground.BG.Blend(ground.FG, 0.16) || got.Divider != got.Border {
		t.Error("structural lines do not share the terminal-derived color")
	}
	if got.Surface.BG != ground.BG.Blend(ground.FG, 0.04) {
		t.Errorf("surface background = %#v", got.Surface.BG)
	}
	if got.Sunken.BG != ground.BG.Blend(ground.FG, 0.08) {
		t.Errorf("sunken background = %#v", got.Sunken.BG)
	}
	if got.Selection.BG != ground.BG.Blend(ground.FG, 0.18) {
		t.Errorf("selection background = %#v", got.Selection.BG)
	}
	if got.Added.BG != ground.BG.Blend(dark.Success.FG, 0.18) {
		t.Errorf("added background = %#v", got.Added.BG)
	}
	if got.Removed.BG != ground.BG.Blend(dark.Danger.FG, 0.18) {
		t.Errorf("removed background = %#v", got.Removed.BG)
	}
	if got.Accent != dark.Accent || got.Success != dark.Success || got.Warning != dark.Warning || got.Danger != dark.Danger || got.Info != dark.Info {
		t.Error("semantic colors changed while fitting neutral roles")
	}
	if got.Scrim != (kit.Scrim{Color: ground.BG, Opacity: 0.55}) {
		t.Errorf("scrim = %#v", got.Scrim)
	}
	if got.Glyphs != kit.ASCII() {
		t.Error("fitting the colors changed the glyphs")
	}
}

func TestSuitedThemeChangesWithTerminalPalette(t *testing.T) {
	a := kit.Suited(grid.Ground{FG: rgb(0xF0, 0xF0, 0xF0), BG: rgb(0x10, 0x10, 0x10)}, "C")
	b := kit.Suited(grid.Ground{FG: rgb(0xD0, 0xC0, 0xB0), BG: rgb(0x20, 0x18, 0x10)}, "C")

	if a.Muted == b.Muted || a.Surface == b.Surface || a.Selection == b.Selection {
		t.Error("different terminal palettes produced the same neutral roles")
	}
}

// palette holds the colors that the roles of a built-in theme share.
type palette struct {
	text, muted, subtle, accent     grid.Color
	success, warning, danger, info  grid.Color
	line, surface, sunken, selected grid.Color
	added, removed                  grid.Color
}

func (p palette) theme() kit.Theme {
	return kit.Theme{
		Text:      grid.Style{FG: p.text},
		Muted:     grid.Style{FG: p.muted},
		Subtle:    grid.Style{FG: p.subtle},
		Strong:    grid.Style{FG: p.text, Attr: grid.Bold},
		Heading:   grid.Style{FG: p.text, Attr: grid.Bold},
		Accent:    grid.Style{FG: p.accent},
		Success:   grid.Style{FG: p.success},
		Warning:   grid.Style{FG: p.warning},
		Danger:    grid.Style{FG: p.danger},
		Info:      grid.Style{FG: p.info},
		Border:    grid.Style{FG: p.line},
		Divider:   grid.Style{FG: p.line},
		Selection: grid.Style{BG: p.selected},
		Surface:   grid.Style{BG: p.surface},
		Sunken:    grid.Style{BG: p.sunken},
		Added:     grid.Style{FG: p.success, BG: p.added},
		Removed:   grid.Style{FG: p.danger, BG: p.removed},
		Context:   grid.Style{FG: p.muted},
		Scrim:     kit.Scrim{Color: rgb(0, 0, 0), Opacity: 0.5},
	}
}

func rgb(r, g, b uint8) grid.Color { return grid.RGBColor(r, g, b) }
