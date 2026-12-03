// Package puritytest checks how repeated measurement and painting affect a component's state and output.
package puritytest

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

// Case exercises one receiver. Presentation snapshots and layout caches stay out
// of State: they describe the frame just built, while State says what the
// component means.
type Case struct {
	Name          string
	Width, Height int
	Draw          func(grid.View)
	// Measure is optional for components that only draw.
	Measure func(int) int
	State   func() any
}

// Widget mounts widget and measures it through HeightForWidth when it has one.
func Widget(scenes *scenetest.Scope, name string, widget any, state func() any) Case {
	root := scenes.Mount(widget)
	var measure func(int) int
	if sized, ok := widget.(interface{ HeightForWidth(width int) int }); ok {
		measure = sized.HeightForWidth
	}
	return Case{Name: name, Width: 24, Height: 6, Draw: root.Draw, Measure: measure, State: state}
}

// Run measures and draws each component twice from the same state.
func Run(t *testing.T, cases []Case) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) { tc.check(t) })
	}
}

func (tc Case) check(t *testing.T) {
	t.Helper()
	before := tc.State()
	unchanged := func(phase string) {
		t.Helper()
		if after := tc.State(); !reflect.DeepEqual(after, before) {
			t.Fatalf("%s changed semantic state\n before: %#v\n  after: %#v", phase, before, after)
		}
	}
	if tc.Measure != nil {
		first := tc.Measure(tc.Width)
		unchanged("first HeightForWidth")
		if second := tc.Measure(tc.Width); second != first {
			t.Fatalf("two HeightForWidth calls from the same state returned %d and %d", first, second)
		}
		unchanged("second HeightForWidth")
	}
	first := capture(t, tc.Width, tc.Height, tc.Draw)
	unchanged("first Draw")
	second := capture(t, tc.Width, tc.Height, tc.Draw)
	unchanged("second Draw")
	if first != second {
		t.Fatal("two Draw calls from the same state produced different frames")
	}
}

type frame struct {
	bytes  string
	cursor grid.Cursor
}

func capture(t *testing.T, width, height int, draw func(grid.View)) frame {
	t.Helper()
	screen := grid.NewScreen(width, height)
	draw(screen.Frame())
	var output bytes.Buffer
	if err := screen.Flush(&output); err != nil {
		t.Fatalf("flush captured frame: %v", err)
	}
	return frame{bytes: output.String(), cursor: screen.Cursor()}
}
