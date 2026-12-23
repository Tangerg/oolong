package base_test

import (
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestALabelledChoiceEndsTheGestureItAccepted(t *testing.T) {
	for _, end := range []string{"outside release", "label press", "blur"} {
		t.Run(end, func(t *testing.T) {
			scenes := scenetest.For(t)
			choice := base.NewSelect(base.SelectConfig[string]{Items: base.Options("a", "b", "c")})
			field := base.NewField(base.FieldConfig{Label: "Choice", Control: choice})
			root := scenes.Mount(field)
			root.Draw(grid.NewSurface(8, 4).View())
			scenes.Focus(field, true)
			if !root.Handle(regionPress(1, 1)) {
				t.Fatal("primary press refused")
			}
			switch end {
			case "outside release":
				root.Handle(regionRelease(1, 8))
			case "label press":
				root.Handle(regionPress(1, 0))
			case "blur":
				scenes.Focus(field, false)
			}
			if root.Handle(regionDrag(1, 3)) && end != "blur" {
				t.Fatal("ended gesture continued selecting")
			}
			if choice.Value() != "a" {
				t.Fatalf("orphan drag selected %q", choice.Value())
			}
		})
	}
}

func TestAClippedFieldRejectsInvisiblePresses(t *testing.T) {
	field, _ := lineField("Label", "", nil)
	root := scenetest.For(t).Mount(field)
	root.Draw(grid.NewSurface(3, 1).View().Sub(image.Rect(-2, -1, 8, 4)))
	if root.Handle(regionPress(0, 1)) {
		t.Fatal("clipped part of the field accepted a press")
	}
}

func TestPrimaryControlsRejectAnotherButtonsDrag(t *testing.T) {
	scenes := scenetest.For(t)

	for _, name := range []string{"pointer", "slider", "editor"} {
		t.Run(name, func(t *testing.T) {
			var handle func(input.Event) bool
			switch name {
			case "pointer":
				handle = newPointerControl(t, image.Rect(0, 0, 8, 1)).Handle
			case "slider":
				root := scenes.Mount(base.NewSlider(base.SliderConfig{Maximum: 7}))
				root.Draw(grid.NewSurface(8, 1).View())
				handle = root.Handle
			case "editor":
				root := scenes.Mount(base.NewEditor(base.EditorConfig{Initial: "abcdefg"}))
				root.Draw(grid.NewSurface(8, 1).View())
				handle = root.Handle
			}
			if !handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(1, 0)}) {
				t.Fatal("primary press refused")
			}
			if handle(input.Mouse{Action: input.MouseDrag, Button: input.ButtonRight, Pos: image.Pt(6, 0)}) {
				t.Fatal("another button's drag was accepted")
			}
			if !handle(input.Mouse{Action: input.MouseDrag, Button: input.ButtonNone, Pos: image.Pt(4, 0)}) {
				t.Fatal("foreign drag canceled the accepted capture")
			}
		})
	}
}

func TestAChoiceDoesNotScrollThroughItsLabel(t *testing.T) {
	choice := base.NewSelect(base.SelectConfig[string]{Items: base.Options("a", "b", "c")})
	root := scenetest.For(t).Mount(base.NewField(base.FieldConfig{Label: "Choice", Control: choice}))
	root.Draw(grid.NewSurface(8, 2).View())
	if root.Handle(input.Mouse{Action: input.WheelDown, Pos: image.Pt(0, 0)}) {
		t.Fatal("label wheel was treated as a list wheel")
	}
	if !root.Handle(input.Mouse{Action: input.WheelDown, Pos: image.Pt(0, 1)}) {
		t.Fatal("visible list wheel was refused")
	}
}
