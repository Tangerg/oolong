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
	v := &Viewport{}
	v.group = scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{
			Measure:   layout.MeasureRows(v.HeightForWidth),
			Focusable: v.filled,
			Semantics: func() scene.Semantic { return scene.Semantic{Role: scene.RoleDocument} },
			Actions:   []scene.ActionBinding{v.scroll.action("Scroll content", v.scrollable)},
			Paint: func(frame scene.Frame) {
				w, h := frame.Size()
				v.scroll.Stage(frame, v.Content().Measure(layout.Down, w), h)
			},
			Shortcut: v.resume,
			Handle:   v.handleEvent,
		},
		Layout: func(space scene.Space, items []scene.Item) []image.Rectangle {
			if len(items) == 0 {
				return nil
			}
			total := items[0].Element.Measure(layout.Down, space.X)
			offset := v.scroll.Resolve(total, space.Y)
			return []image.Rectangle{grid.Area(0, -offset, space.X, total)}
		},
	})
	v.scroll.element = v.group.Element()
	v.keys = newBindings(bindingsConfig{element: v.group.Element(), keys: config.Keys, defaults: scrollKeys, do: v.Do, live: v.filled})
	v.SetContent(config.Content)
	return v
}

func (v *Viewport) scrollable(ScrollRequest) scene.Availability {
	if !v.filled() {
		return scene.Unavailable("viewport has no content")
	}
	return scene.Availability{}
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
