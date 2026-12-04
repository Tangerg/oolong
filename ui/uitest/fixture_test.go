package uitest_test

import (
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Runtime scenarios use an unstyled custom scene leaf, independent of base/kit.
type fixtureView interface {
	Draw(view grid.View)
	Handle(event input.Event) bool
}

func fixtureElement(component fixtureView) scene.Element {
	if component == nil {
		return scene.Element{}
	}
	return scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) { component.Draw(frame.View) },
		Handle: func(event scene.Event) scene.EventResult {
			return scene.EventResult{Consumed: component.Handle(event.Input())}
		},
	})
}
