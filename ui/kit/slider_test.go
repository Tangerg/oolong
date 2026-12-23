package kit_test

import (
	"image"
	"strconv"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestSliderComposesLabelTrackThumbAndValue(t *testing.T) {
	scenes := scenetest.For(t)

	slider := kit.NewSlider(kit.SliderConfig{Behavior: base.SliderConfig{Maximum: 10, Label: "speed"}, Scope: kit.Theme{Glyphs: kit.Unicode()}.Scope()})
	slider.Controller().Set(5)
	gridtest.RequireRows(t, scenes.Paint(20, 1, slider), []string{"speed.──────●─────.5"})

	if !scenes.Mount(slider).Handle(input.Mouse{Pos: image.Pt(17, 0), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("slider declined the end of its visible track")
	}
	if got := slider.Controller().Value(); got != 10 {
		t.Fatalf("press on track end chose %d, want 10", got)
	}
	if scenes.Mount(slider).Handle(input.Mouse{Pos: image.Pt(2, 0), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("slider accepted a press on its label")
	}
}

func TestSliderMayFormatItsValue(t *testing.T) {
	scenes := scenetest.For(t)

	slider := kit.NewSlider(kit.SliderConfig{Behavior: base.SliderConfig{Minimum: 1, Maximum: 8, Label: "workers"}, Scope: kit.Theme{Glyphs: kit.ASCII()}.Scope()})
	slider.Controller().Set(3)
	slider.SetFormat(func(value int) string { return strconv.Itoa(value) + "x" })
	gridtest.RequireRows(t, scenes.Paint(18, 1, slider), []string{"workers.--O----.3x"})
}

func TestSliderNeverClipsAFormattedValueIntoAnotherNumber(t *testing.T) {
	scenes := scenetest.For(t)

	slider := kit.NewSlider(kit.SliderConfig{Behavior: base.SliderConfig{Maximum: 100}, Scope: kit.Theme{Glyphs: kit.ASCII()}.Scope()})
	slider.Controller().Set(50)
	slider.SetFormat(func(int) string { return "7000%" })
	gridtest.RequireRows(t, scenes.Paint(3, 1, slider), []string{"-O-"})
	gridtest.RequireRows(t, scenes.Paint(5, 1, slider), []string{"7000%"})
}
