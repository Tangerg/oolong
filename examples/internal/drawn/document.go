package drawn

import (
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

type document struct {
	heading kit.Label
	body    func(grid.View)
	footer  grid.Drawable
	keys    keymap.Map
	quit    func()
}

func Document(cfg DocumentConfig) scene.Element {
	const quit keymap.Action = "quit"
	d := &document{heading: kit.Label{Text: cfg.Title, Style: cfg.Theme.Heading}, body: cfg.Draw, quit: cfg.Quit}
	d.keys.Bind(quit, input.Chord{Rune: 'q'})
	d.keys.Bind(quit, input.Ctrl.Rune('c'))
	d.footer = kit.Help{Theme: cfg.Theme, Keys: &d.keys, Show: []keymap.Action{quit}}
	if cfg.Err != nil {
		d.footer = kit.Label{Text: cfg.Err.Error(), Style: cfg.Theme.Danger}
	}
	return Element(cfg.Key, d)
}

func (d *document) Draw(view grid.View) {
	rows := view.Subs((layout.Flow{Axis: layout.Down}).Rects(view.Bounds().Size(), []layout.Slot{
		{Size: layout.Fixed(1)},
		{Size: layout.Flex(1)},
		{Size: layout.Fixed(1)},
	}))
	d.heading.Draw(rows[0])
	d.body(rows[1])
	d.footer.Draw(rows[2])
}

func (d *document) Handle(event input.Event) bool {
	key, ok := event.(input.Key)
	if !ok {
		return false
	}
	if _, bound := d.keys.ActionFor(key); !bound {
		return false
	}
	d.quit()
	return true
}
