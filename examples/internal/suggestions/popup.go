// Package suggestions places a completion list above an example's editor.
// The application supplies the token grammar and the rows for each query.
package suggestions

import (
	"context"
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type Config struct {
	Editor *kit.Editor
	// Content is what the popup covers part of. Its last rows are the editor.
	Content      scene.Element
	Theme        kit.Theme
	Title        string
	MinColumns   int
	MaxRows      int
	Keys         *keymap.Map
	CurrentToken func() (base.Token, bool)
	Candidates   func(query string) []base.Candidate
}

// New returns the content with the popup over it. An open popup is asked for a key
// before anything in the content. The editor stays bound for the lifetime of the
// element. Acceptance replaces the entire token after the prefix, including any suffix
// to the right of the cursor.
func New(cfg Config) (*base.Completion, scene.Element) {
	editor := cfg.Editor
	list := base.NewCompletion(base.CompletionConfig{
		Look: cfg.Theme.Look(), MaxRows: cfg.MaxRows, Keys: cfg.Keys,
		CurrentToken: cfg.CurrentToken,
		Source: func(_ context.Context, token base.Token, deliver func([]base.Candidate)) {
			deliver(cfg.Candidates(token.Query))
		},
		Accept: func(candidate base.Candidate, token base.Token) {
			editor.Controller().Replace(token.Line, token.Start, token.End, candidate.Text)
		},
	})
	help := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		kit.Help{Theme: cfg.Theme, Keys: list.Bindings(), Show: []keymap.Action{base.Accept}}.Draw(frame.View)
	}})
	body := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{
		{Element: list.Element(), Size: layout.Measured(0, 0)},
		{Element: help, Size: layout.Fixed(1)},
	}})
	panel := kit.NewPanel(kit.PanelConfig{
		Scope: cfg.Theme.Scope(), Content: body.Element(),
		Frame: kit.Frame{Padding: layout.Symmetric(0, 1), Title: cfg.Title},
	})
	unbind := list.Bind(editor.Controller())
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
	assisted := scene.NewGroup(scene.GroupConfig{Overlay: true, Element: scene.ElementConfig{
		Shortcut: list.Bindings().Answer,
	}, Items: []scene.Item{{Element: cfg.Content}, {Element: popup.Element()}}})
	return list, assisted.Element()
}
