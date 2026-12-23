// Package drawn builds the whole screen of an example that only shows something.
package drawn

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type DocumentConfig struct {
	Key, Title string
	Theme      kit.Theme
	Draw       func(grid.View)
	Err        error
	Quit       func()
}

// Document is a heading, a body and a footer naming the key that leaves. An error takes
// the footer's place.
func Document(cfg DocumentConfig) scene.Element {
	const quit keymap.Action = "quit"
	keys := &keymap.Map{}
	keys.Bind(quit, input.Chord{Rune: 'q'})
	keys.Bind(quit, input.Ctrl.Rune('c'))
	page := scene.NewElement(scene.ElementConfig{Key: cfg.Key, Paint: func(frame scene.Frame) {
		rows := frame.View.Subs((layout.Flow{Axis: layout.Down}).Rects(frame.Bounds().Size(), []layout.Slot{
			{Size: layout.Fixed(1)},
			{Size: layout.Flex(1)},
			{Size: layout.Fixed(1)},
		}))
		kit.Label{Text: cfg.Title, Style: cfg.Theme.Heading}.Draw(rows[0])
		cfg.Draw(rows[1])
		if cfg.Err != nil {
			kit.Label{Text: cfg.Err.Error(), Style: cfg.Theme.Danger}.Draw(rows[2])
			return
		}
		kit.Help{Theme: cfg.Theme, Keys: keys, Show: []keymap.Action{quit}}.Draw(rows[2])
	}})
	return base.NewShortcuts(base.ShortcutsConfig{Content: page, Keys: keys, Do: func(keymap.Action) bool {
		cfg.Quit()
		return true
	}}).Element()
}
