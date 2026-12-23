package base

import (
	"slices"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Layers is content with a stack of overlays above it, such as dialogs and popups. The one
// shown last is on top: it draws over the others and, if it is modal, has the keyboard.
// Overlays place themselves. Create it with [NewLayers]. Layers must not be copied after
// first use.
type Layers struct {
	_     identity.NoCopy
	group *scene.Group
}

type LayersConfig struct {
	Content scene.Element
}

// NewLayers panics if the content is mounted elsewhere.
func NewLayers(config LayersConfig) *Layers {
	l := &Layers{group: scene.NewGroup(scene.GroupConfig{Overlay: true})}
	l.SetContent(config.Content)
	return l
}

func (l *Layers) Element() scene.Element { return l.group.Element() }

func (l *Layers) Content() scene.Element {
	item, ok := l.group.At(0)
	if !ok || item.Key != layersContentKey {
		return scene.Element{}
	}
	return item.Element
}

// SetContent panics if content is mounted elsewhere.
func (l *Layers) SetContent(content scene.Element) {
	overlays := l.Overlays()
	items := make([]scene.Item, 0, len(overlays)+1)
	if !content.IsZero() {
		items = append(items, scene.Item{Key: layersContentKey, Element: content})
	}
	for _, overlay := range overlays {
		items = append(items, scene.Item{Element: overlay})
	}
	l.set(items)
}

// Overlays returns the overlays from the bottom to the top.
func (l *Layers) Overlays() []scene.Element {
	var overlays []scene.Element
	for _, item := range l.group.Items() {
		if item.Key != layersContentKey {
			overlays = append(overlays, item.Element)
		}
	}
	return overlays
}

func (l *Layers) Top() (scene.Element, bool) {
	overlays := l.Overlays()
	if len(overlays) == 0 {
		return scene.Element{}, false
	}
	return overlays[len(overlays)-1], true
}

// Show puts overlay on top. One that is already shown stays mounted. It panics for the zero
// element and for one that is mounted elsewhere.
func (l *Layers) Show(overlay scene.Element) {
	if overlay.IsZero() {
		panic("base: Layers cannot show the zero element")
	}
	items := l.group.Items()
	if at := slices.IndexFunc(items, func(item scene.Item) bool {
		return item.Key != layersContentKey && item.Element == overlay
	}); at >= 0 {
		if err := l.group.Move(at, len(items)-1); err != nil {
			panic(err)
		}
		return
	}
	l.set(append(items, scene.Item{Element: overlay}))
}

// Dismiss removes overlay and reports whether it was shown.
func (l *Layers) Dismiss(overlay scene.Element) bool {
	items := l.group.Items()
	kept := slices.DeleteFunc(slices.Clone(items), func(item scene.Item) bool {
		return item.Key != layersContentKey && item.Element == overlay
	})
	if len(kept) == len(items) {
		return false
	}
	l.set(kept)
	return true
}

func (l *Layers) set(items []scene.Item) {
	if err := l.group.Set(items...); err != nil {
		panic(err)
	}
}

const layersContentKey = "layers-content"
