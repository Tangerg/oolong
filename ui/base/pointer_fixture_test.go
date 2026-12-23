package base_test

import (
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func regionPress(x, y int) input.Mouse {
	return input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(x, y)}
}

func regionDrag(x, y int) input.Mouse {
	return input.Mouse{Action: input.MouseDrag, Button: input.ButtonLeft, Pos: image.Pt(x, y)}
}

func regionRelease(x, y int) input.Mouse {
	return input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft, Pos: image.Pt(x, y)}
}

// pointerControl is the smallest control around a [base.Pointer]: it stages one area
// and hands the pointer every event its element receives.
type pointerControl struct {
	base.Pointer
	root *scenetest.Scene
	area image.Rectangle
}

func newPointerControl(t *testing.T, area image.Rectangle) *pointerControl {
	t.Helper()
	c := &pointerControl{}
	c.root = scenetest.For(t).Mount(scene.NewElement(scene.ElementConfig{
		Focusable: func() bool { return true },
		Paint:     func(frame scene.Frame) { c.Stage(frame, c.area) },
		Handle: func(event scene.Event) scene.EventResult {
			mouse, _ := event.Input().(input.Mouse)
			accepted := c.Pointer.Handle(event)
			return scene.EventResult{Consumed: accepted, Capture: accepted && mouse.Action == input.MouseDown}
		},
	}))
	c.Show(area)
	return c
}

// Show draws a frame with the control at area.
func (c *pointerControl) Show(area image.Rectangle) {
	c.area = area
	c.root.Draw(grid.NewSurface(20, 20).View())
}

// Handle delivers event through the scene.
func (c *pointerControl) Handle(event input.Event) bool { return c.root.Handle(event) }
