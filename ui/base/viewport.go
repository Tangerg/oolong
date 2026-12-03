package base

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/childslot"
)

// ViewportConfig supplies one scene child and a scroll key map.
type ViewportConfig struct {
	Content scene.Element
	Keys    *keymap.Map
}

// Viewport composes one scroll intention with a scene layout. The scene clips and
// transforms the child route; the viewport does not forward input or focus itself.
// Viewport must not be copied after first use; its collaborators share one live identity.
type Viewport struct {
	keys   keyBinding
	scroll Scroll
	group  *scene.Group
}

// NewViewport composes a child and scroll intent. It panics if the child already belongs to another scene relation.
func NewViewport(config ViewportConfig) *Viewport {
	p := &Viewport{keys: keyBinding{current: config.Keys}}
	p.SetContent(config.Content)
	return p
}

func (p *Viewport) ensure() {
	if p.group != nil {
		return
	}
	p.group = scene.NewGroup(scene.GroupConfig{Element: scene.ElementConfig{
		Measure: layout.MeasureRows(p.HeightForWidth), Focusable: func() bool { return !p.Content().IsZero() },
		Semantics: func() scene.Semantic { return scene.Semantic{Role: scene.RoleDocument} },
		Actions: []scene.ActionBinding{p.scroll.action("Scroll content", func(ScrollRequest) scene.Availability {
			if p.Content().IsZero() {
				return scene.Unavailable("viewport has no content")
			}
			return scene.Availability{}
		})},
		Paint: func(frame scene.Frame) {
			w, h := frame.Size()
			p.scroll.Stage(frame, p.Content().Measure(layout.Down, w), h)
		},
		Handle: func(event scene.Event) scene.EventResult { return scene.EventResult{Consumed: p.Handle(event.Input())} },
	}, Layout: func(space image.Point, items []scene.Item) []image.Rectangle {
		if len(items) == 0 {
			return nil
		}
		total := items[0].Element.Measure(layout.Down, space.X)
		offset := p.scroll.Resolve(total, space.Y)
		return []image.Rectangle{grid.Area(0, -offset, space.X, total)}
	}})
	p.scroll.element = p.group.Element()
	p.keys.attach(p.scroll.element)
}

func (p *Viewport) Element() scene.Element {
	p.ensure()
	return p.group.Element()
}

func (p *Viewport) Content() scene.Element { return childslot.Content(p.group) }

// SetContent replaces the child and requests focus transfer when appropriate. It panics for an invalid scene relation or mutation during presentation or observation.
func (p *Viewport) SetContent(content scene.Element) {
	p.ensure()
	childslot.Set(p.group, content)
}

// Scroll returns the sole scrolling intention owner used by this viewport.
func (p *Viewport) Scroll() *Scroll { return &p.scroll }

func (p *Viewport) HeightForWidth(width int) int { return p.Content().Measure(layout.Down, width) }

// Handle scrolls for a key in the viewport's map or a wheel turn, reporting whether
// it consumed the event. A composition that keeps keyboard focus elsewhere, such as
// on a form beside the document it concerns, forwards input here.
func (p *Viewport) Handle(event input.Event) bool {
	if p.Content().IsZero() {
		return false
	}
	if mouse, ok := event.(input.Mouse); ok {
		return p.scroll.HandleWheel(mouse)
	}
	requireMutable(p.scroll.element)
	return p.keys.handle(event, &p.scroll.element, scrollKeys, p.Do)
}

func (p *Viewport) Do(action keymap.Action) bool {
	return p.scroll.Do(action)
}

func (p *Viewport) Keys() *keymap.Map { return p.keys.current }

// KeysFor is what the effective key map binds to action, defaults included.
func (p *Viewport) KeysFor(action keymap.Action) []input.Keys {
	return p.keys.bound(scrollKeys, action)
}

func (p *Viewport) SetKeys(keys *keymap.Map) {
	p.keys.set(p.Element(), keys)
}
