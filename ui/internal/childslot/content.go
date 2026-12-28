// Package childslot manages the optional child of a scene group.
package childslot

import (
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Content returns the installed child, or the zero element for an empty slot.
func Content(group *scene.Group) scene.Element {
	item, _ := group.At(0)
	return item.Element
}

// Set replaces the child and moves focus to the new one if the old one had it. Like any
// change of the scene, it panics during presentation or observation.
func Set(group *scene.Group, next scene.Element) {
	if err := group.Element().CheckMutation(); err != nil {
		panic(err)
	}
	previous := Content(group)
	if previous == next {
		return
	}
	transfer := previous.FocusedWithin()
	var items []scene.Item
	if !next.IsZero() {
		items = []scene.Item{{Element: next, Size: layout.Flex(1)}}
	}
	if err := group.Set(items...); err != nil {
		panic(err)
	}
	if transfer {
		_ = next.RequestFocusFirst() // The new content may hold nothing to focus.
	}
}
