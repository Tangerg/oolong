package base_test

import (
	"reflect"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestButtonAndTabsDrawTheirMeasuredTextProjection(t *testing.T) {
	for _, component := range []struct {
		name string
		new  func(string) scene.Element
	}{
		{name: "button", new: func(label string) scene.Element {
			return base.NewButton(base.ButtonConfig{Label: label}).Element()
		}},
		{name: "tabs", new: func(label string) scene.Element {
			return base.NewTabs(base.TabsConfig{Items: []base.Tab{{Title: label}}}).Element()
		}},
	} {
		t.Run(component.name, func(t *testing.T) {
			for _, test := range []struct {
				name, source, shown string
				width               int
			}{
				{name: "tab", source: "a\tb", shown: "a       b", width: 9},
				{name: "separated variation selector", source: "❤\n\ufe0fX", shown: "❤X", width: 2},
				{name: "separated combining mark", source: "a\x00\u0301X", shown: "aX", width: 2},
				{name: "malformed byte", source: "a\xffX", shown: "aX", width: 2},
				{name: "wide cluster", source: "👩🏽‍💻X", shown: "👩🏽‍💻X", width: 3},
				{name: "leading combining mark", source: "\u0301X", shown: "X", width: 1},
			} {
				t.Run(test.name, func(t *testing.T) {
					element := component.new(test.source)
					if got := element.Measure(layout.Across, 1); got != test.width {
						t.Fatalf("measured width = %d, want %d", got, test.width)
					}
					root, err := scene.NewRoot(scene.RootConfig{Element: element})
					testcheck.NoError(t, err)
					t.Cleanup(root.Close)
					for _, width := range []int{test.width, max(test.width-1, 1)} {
						for _, offset := range []int{0, 3} {
							actual := grid.NewSurface(width+offset, 1)
							expected := grid.NewSurface(width+offset, 1)
							if offset > 0 {
								actual.View().Text(offset-1, 0, "Z", grid.Style{})
								expected.View().Text(offset-1, 0, "Z", grid.Style{})
							}
							area := grid.Area(offset, 0, width, 1)
							candidate, err := root.Prepare(actual.View().Sub(area))
							testcheck.NoError(t, err)
							candidate.Abort()
							expected.View().Sub(area).Text(0, 0, test.shown, grid.Style{})
							if got, want := actual.Rows(), expected.Rows(); !reflect.DeepEqual(got, want) {
								t.Fatalf("width %d, offset %d: drawn %q, want %q", width, offset, got, want)
							}
						}
					}
				})
			}
		})
	}
}

func TestCompletionRightAlignsItsTruncatedDetailProjection(t *testing.T) {
	surface := grid.NewSurface(6, 1)
	base.DefaultCompletionRenderer{}.DrawRow(surface.View(), base.Candidate{Text: "C", Detail: "界界"}, false, base.Look{})
	if got, want := surface.Rows()[0], "C   界"; got != want {
		t.Fatalf("completion = %q, want %q", got, want)
	}
	if got, ok := surface.CellAt(5, 0); !ok || got.Width() != 0 {
		t.Fatalf("rightmost column = %+v, want the detail's continuation", got)
	}
}
