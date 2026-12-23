// Package base provides controls without a style. A constructor returns a controller
// whose [scene.Element] the caller mounts; the scene then sends it focus, keys and
// pointer events.
//
// Use controllers on the UI goroutine. Changing one while a frame is presented,
// observed or pending panics. Its Draw and Stage panic unless the element is mounted in
// the scene of the given frame, and during a read-only projection.
package base

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

// RowGutter draws beside text, for example line numbers. Draw must not change or keep
// rows.
type RowGutter interface {
	Width(lines int) int
	Draw(view grid.View, rows []text.Row)
}

func always() bool { return true }

func readProjection[T any](element scene.Element, read func() T) T {
	var result T
	element.ReadOnly(func() { result = read() })
	return result
}

// removed reports whether element has left the scene it was in. One that was never in a
// scene works without it.
func removed(element scene.Element) bool { return element.HasBeenAttached() && !element.Alive() }

func requireMutable(elements ...scene.Element) {
	for _, element := range elements {
		if err := element.CheckMutation(); err != nil {
			panic(err)
		}
	}
}

func requireNonNegative(name string, value int) {
	if value < 0 {
		panic("base: " + name + " cannot be negative")
	}
}

func requireProjection(element scene.Element, frame scene.Frame) {
	if err := element.CheckProjection(frame); err != nil {
		panic(err)
	}
}
