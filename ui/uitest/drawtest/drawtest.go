// Package drawtest checks that repeated measurement and painting preserve semantic state and terminal output.
package drawtest

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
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
	// State returns an owned snapshot of semantic state. Omit it for output-only checks.
	State func() any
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

// Frame records both the flushed bytes and the requested cursor. Frames are comparable.
type Frame struct {
	Output string
	Cursor grid.Cursor
}

// Capture paints a fresh screen at the given size and flushes it to memory.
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
