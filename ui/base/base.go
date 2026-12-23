// Package base supplies unstyled behavior composed from scene, text and layout.
// Controllers own semantic state; scene owns their actual attachment and input route.
// A constructor builds a controller together with the one [scene.Element] that
// presents it, so a controller has no unattached form with its own rules.
//
// Mutating methods run on the UI owner sequence. Mounted controllers reject
// mutation during scene presentation, observation or a pending frame. Input reaches
// a controller through the scene that mounted its element, which keeps focus, capture
// and the frame a pointer addressed under one owner; [Bindings.Handle] passes a key
// to a control that does not hold focus.
//
// Draw and Stage on controllers with an Element require that element to be mounted
// in the supplied frame's scene and panic during read-only projection. Independent
// Scroll and Pointer atoms instead follow the supplied frame's preparation lifetime.
package base

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

// RowGutter paints decorations without taking ownership of text or its positions.
// Draw borrows rows for the call: their content is the drawn text itself, so a
// gutter neither modifies nor keeps it.
type RowGutter interface {
	Width(lines int) int
	Draw(view grid.View, rows []text.Row)
}

// always is the eligibility of a control that takes focus whenever it is enabled.
func always() bool { return true }

func readProjection[T any](element scene.Element, read func() T) T {
	var result T
	element.ReadOnly(func() { result = read() })
	return result
}

// removed reports that element was in a scene and is in none now. One that has never
// been in a scene works without it.
func removed(element scene.Element) bool { return element.HasBeenAttached() && !element.Alive() }

func requireMutable(elements ...scene.Element) {
	for _, element := range elements {
		if err := element.CheckMutation(); err != nil {
			panic(err)
		}
	}
}

// requireNonNegative is the one rule for counts of rows, gaps and items: a
// constructor and its setter refuse a negative value in the same words.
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
