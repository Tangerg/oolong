package drawtest_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/uitest/drawtest"
)

func TestCaptureKeepsTerminalOutputAndCursor(t *testing.T) {
	paint := func(view grid.View) { view.Text(0, 0, "row", grid.Style{}) }
	plain := drawtest.Capture(t, 8, 1, paint)
	withCursor := drawtest.Capture(t, 8, 1, func(view grid.View) {
		paint(view)
		view.PlaceCursor(3, 0, grid.CursorStyle{Shape: grid.CursorBar})
	})
	if !strings.Contains(plain.Output, "row") || plain.Cursor == withCursor.Cursor || withCursor.Cursor.Style.Shape != grid.CursorBar {
		t.Fatalf("frames with and without a requested cursor: %+v, %+v", withCursor, plain)
	}
}
