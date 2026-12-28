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

type ViewportConfig struct {
	Content scene.Element
	// Keys may be nil, which uses [DefaultScrollKeys].
	Keys *keymap.Map
}

// Viewport shows part of an element that is taller than the space for it, and scrolls it.
// Create it with [NewViewport]. A Viewport must not be copied after first use.
type Viewport struct {
	keys   *Bindings
	scroll Scroll
	group  *scene.Group
}

// NewViewport panics if the content is mounted elsewhere.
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
	}, Layout: func(space scene.Space, items []scene.Item) []image.Rectangle {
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

func (v *Viewport) resume(event scene.Event) scene.EventResult { return v.keys.resume(event) }

func (v *Viewport) handleEvent(event scene.Event) scene.EventResult {
	if mouse, ok := event.Input().(input.Mouse); ok {
		return event.Result(v.filled() && v.scroll.HandleWheel(mouse))
	}
	return v.keys.Answer(event)
}

func (v *Viewport) Element() scene.Element { return v.group.Element() }

// Bindings uses [DefaultScrollKeys] until a map is set.
func (v *Viewport) Bindings() *Bindings { return v.keys }

func (v *Viewport) Content() scene.Element { return childslot.Content(v.group) }

func (v *Viewport) filled() bool { return !v.Content().IsZero() }

// SetContent panics if content is mounted elsewhere.
func (v *Viewport) SetContent(content scene.Element) {
	childslot.Set(v.group, content)
}

func (v *Viewport) Scroll() *Scroll { return &v.scroll }

func (v *Viewport) HeightForWidth(width int) int { return v.Content().Measure(layout.Down, width) }

func (v *Viewport) Do(action keymap.Action) bool {
	return v.scroll.Do(action)
}
