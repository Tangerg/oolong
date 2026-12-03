// Package childslot manages the optional content of single-child scene groups.
package childslot

import (
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Content returns the installed child. An uninitialized slot is empty.
func Content(group *scene.Group) scene.Element {
	if group == nil {
		return scene.Element{}
	}
	item, _ := group.At(0)
	return item.Element
}

// Set replaces the optional child and transfers focus if the old child held it.
// It panics on an invalid relation or mutation during presentation or observation.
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
		_ = next.RequestFocusFirst()
	}
}
