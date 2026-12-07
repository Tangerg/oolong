package grid

import (
	"errors"
	"slices"
	"testing"
)

// A native paint region that crosses the edge between two of a capture's
// drawings fits in neither, and is still native paint the capture cannot keep.
func TestCaptureRefusesNativePaintAcrossItsDrawings(t *testing.T) {
	const width = 4
	window := captureWindowCells / width
	body := drawableFunc{rows: 2 * window, draw: func(v View) {
		v.Paint(Area(0, window-1, 1, 2), 1, &retainedPainter{})
	}}
	if _, err := Capture(CaptureConfig{Content: body, Width: width}); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("native paint across drawings=%v", err)
	}
}

// The scratch a capture draws through holds one window of cells however tall
// the content is, so its memory follows the width rather than the height.
func TestCaptureDrawsThroughAScratchOfOneWindow(t *testing.T) {
	const width, height = 160, 2000
	body := drawableFunc{rows: height, draw: func(v View) {
		if visible := v.Visible(); visible.Dx()*visible.Dy() > captureWindowCells {
			t.Errorf("drew through %v, more than %d cells", visible, captureWindowCells)
		}
	}}
	if _, err := Capture(CaptureConfig{Content: body, Width: width}); err != nil {
		t.Fatal(err)
	}
}

// StoredBytes is what a capture keeps: its row ends, runs, text and one copy of
// each link target.
func TestFrozenStoredBytesCountsWhatItKeeps(t *testing.T) {
	links := []string{"https://example.test/a", "https://example.test/bb"}
	body := drawableFunc{rows: 4, draw: func(v View) {
		for y := range 4 {
			x := v.Text(y, y, "a 中 b", Style{Attr: Bold})
			x += v.Text(x, y, " c", Style{})
			v.Link(0, y, x, links[y%2])
		}
	}}
	frozen, err := Capture(CaptureConfig{Content: body, Width: 20})
	if err != nil {
		t.Fatal(err)
	}
	want := int64(len(frozen.rows))*frozenRowBytes + int64(len(frozen.runs))*frozenRunBytes + int64(len(frozen.text))
	for _, link := range links {
		want += int64(len(link))
	}
	if got := frozen.StoredBytes(); got != want {
		t.Fatalf("StoredBytes = %d, want %d", got, want)
	}
}

// A continuation without its head never comes out of a View, but freezing one
// still steps past it instead of stalling, and keeps it as it was.
func TestFreezeKeepsAStrayContinuation(t *testing.T) {
	cells := []Cell{{content: "a"}, {span: -1}, {content: "b"}}
	b := frozenBuilder{limit: 1 << 10}
	if err := b.freeze(cells, &captureStorage{limit: 1 << 10}); err != nil {
		t.Fatal(err)
	}
	rows, err := b.finish().Rows(len(cells))
	if err != nil || len(rows) != 1 || !slices.Equal(rows[0], cells) {
		t.Fatalf("rows = %v, %v", rows, err)
	}
}

type drawableFunc struct {
	rows int
	draw func(View)
}

func (d drawableFunc) HeightForWidth(int) int { return d.rows }
func (d drawableFunc) Draw(v View)            { d.draw(v) }
