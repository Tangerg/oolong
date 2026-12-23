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
	// Keys of nil uses [DefaultScrollKeys].
	Keys *keymap.Map
}

// Viewport composes one scroll intention with a scene layout. The scene clips and
// transforms the child route; the viewport does not forward input or focus itself.
// Viewport must not be copied after first use; its collaborators share one live identity.
type Viewport struct {
	keys   *Bindings
	scroll Scroll
	group  *scene.Group
}

// NewViewport composes a child and scroll intent. It panics if the child already belongs to another scene relation.
func NewViewport(config ViewportConfig) *Viewport {
	p := &Viewport{}
	p.group = scene.NewGroup(scene.GroupConfig{Element: scene.ElementConfig{
		Measure: layout.MeasureRows(p.HeightForWidth), Focusable: p.filled,
		Semantics: func() scene.Semantic { return scene.Semantic{Role: scene.RoleDocument} },
		Actions: []scene.ActionBinding{p.scroll.action("Scroll content", func(ScrollRequest) scene.Availability {
			if !p.filled() {
				return scene.Unavailable("viewport has no content")
			}
			return scene.Availability{}
		})},
		Paint: func(frame scene.Frame) {
			w, h := frame.Size()
			p.scroll.Stage(frame, p.Content().Measure(layout.Down, w), h)
		},
		Shortcut: p.resume, Handle: p.handleEvent,
	}, Layout: func(space image.Point, items []scene.Item) []image.Rectangle {
		if len(items) == 0 {
			return nil
		}
		total := items[0].Element.Measure(layout.Down, space.X)
		offset := p.scroll.Resolve(total, space.Y)
		return []image.Rectangle{grid.Area(0, -offset, space.X, total)}
	}})
	p.scroll.element = p.group.Element()
	p.keys = newBindings(bindingsConfig{element: p.group.Element(), keys: config.Keys, defaults: scrollKeys, do: p.Do, live: p.filled})
	p.SetContent(config.Content)
	return p
}

func (p *Viewport) resume(event scene.Event) scene.EventResult { return p.keys.resume(event) }

func (p *Viewport) handleEvent(event scene.Event) scene.EventResult {
	if mouse, ok := event.Input().(input.Mouse); ok {
		return event.Result(p.filled() && p.scroll.HandleWheel(mouse))
	}
	return p.keys.Answer(event)
}

func (p *Viewport) Element() scene.Element { return p.group.Element() }

// Bindings reads [DefaultScrollKeys] until a map is set. A viewport without content
// answers no key.
func (p *Viewport) Bindings() *Bindings { return p.keys }

func (p *Viewport) Content() scene.Element { return childslot.Content(p.group) }

func (p *Viewport) filled() bool { return !p.Content().IsZero() }

// SetContent replaces the child and requests focus transfer when appropriate. It panics for an invalid scene relation or mutation during presentation or observation.
func (p *Viewport) SetContent(content scene.Element) {
	childslot.Set(p.group, content)
}

// Scroll returns the sole scrolling intention owner used by this viewport.
func (p *Viewport) Scroll() *Scroll { return &p.scroll }

func (p *Viewport) HeightForWidth(width int) int { return p.Content().Measure(layout.Down, width) }

func (p *Viewport) Do(action keymap.Action) bool {
	return p.scroll.Do(action)
}
