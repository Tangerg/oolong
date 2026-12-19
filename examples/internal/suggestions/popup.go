// Package suggestions places a completion list above an example's editor.
// The application supplies the token grammar and the rows for each query.
package suggestions

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type Config struct {
	Editor       *kit.Editor
	Theme        kit.Theme
	Title        string
	MinColumns   int
	MaxRows      int
	Keys         *keymap.Map
	CurrentToken func() (base.Token, bool)
	Candidates   func(query string) []base.Candidate
}

// New binds the editor for the lifetime of the overlay. Acceptance replaces the
// entire token after the prefix, including any suffix to the right of the cursor.
func New(cfg Config) (*base.Completion, scene.Element) {
	editor := cfg.Editor
	glyphs := editor.Glyphs()
	list := base.NewCompletion(base.CompletionConfig{
		Look: cfg.Theme.Look(glyphs), MaxRows: cfg.MaxRows, Keys: cfg.Keys,
		CurrentToken: cfg.CurrentToken,
		Accept: func(candidate base.Candidate, token base.Token) {
			editor.Controller().Replace(token.Line, token.Start, token.End, candidate.Text)
		},
	})
	help := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		kit.Help{Theme: cfg.Theme, Keys: kit.KeysFunc(list.KeysFor), Show: []keymap.Action{base.Accept}}.Draw(frame.View)
	}})
	body := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{
		{Element: list.Element(), Size: layout.Measured(0, 0)},
		{Element: help, Size: layout.Fixed(1)},
	}})
	panel := kit.NewPanel(kit.PanelConfig{Scope: cfg.Theme.Scope(), Box: kit.Box{
		Glyphs: glyphs, Padding: layout.Symmetric(0, 1), Title: cfg.Title,
	}, Content: body.Element()})
	unbind := list.Bind(editor.Controller(), func(request base.CompletionRequest, token base.Token) func() {
		list.Resolve(request, cfg.Candidates(token.Query))
		return nil
	})
	popup := scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{Enabled: list.Open, Detached: unbind}, Items: []scene.Item{{Element: panel.Element()}},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			if !list.Open() {
				return []image.Rectangle{{}}
			}
			const inset = 1
			width := min(max(panel.Element().Measure(layout.Across, space.Y), cfg.MinColumns), layout.Remaining(space.X, 2*inset))
			height := min(panel.HeightForWidth(width), space.Y)
			y := max(space.Y-editor.HeightForWidth(space.X)-height, 0)
			return []image.Rectangle{grid.Area(inset, y, width, height)}
		},
	})
	return list, popup.Element()
}
