// Package drawtest checks that measuring and drawing a component twice changes neither its
// state nor its output.
package drawtest

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
)

type Case struct {
	Name          string
	Width, Height int
	Draw          func(grid.View)
	// Measure may be nil for a component that only draws.
	Measure func(int) int
	// State returns a copy of the state that measuring and drawing must not change, without
	// caches of the layout. If it is nil, only the output is compared.
	State func() any
}

// Run measures and draws every component twice.
func Run(t *testing.T, cases []Case) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) { tc.check(t) })
	}
}

func (tc Case) check(t *testing.T) {
	t.Helper()
	var before any
	if tc.State != nil {
		before = tc.State()
	}
	unchanged := func(phase string) {
		t.Helper()
		if tc.State == nil {
			return
		}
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
	first := Capture(t, tc.Width, tc.Height, tc.Draw)
	unchanged("first Draw")
	second := Capture(t, tc.Width, tc.Height, tc.Draw)
	unchanged("second Draw")
	if first != second {
		t.Fatal("two Draw calls from the same state produced different frames")
	}
}

type Frame struct {
	Output string
	Cursor grid.Cursor
}

// Capture draws on a new screen and returns what it writes to the terminal.
func Capture(tb testing.TB, width, height int, draw func(grid.View)) Frame {
	tb.Helper()
	screen := grid.NewScreen(width, height)
	draw(screen.Frame())
	var output bytes.Buffer
	if err := screen.Flush(&output); err != nil {
		tb.Fatalf("flush captured frame: %v", err)
	}
	return Frame{Output: output.String(), Cursor: screen.Cursor()}
}
