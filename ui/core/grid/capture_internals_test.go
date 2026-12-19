package grid

import (
	"errors"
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

func TestFreezeAdmitsARunBeforeAllocatingIt(t *testing.T) {
	surface := NewSurface(40, 1)
	surface.View().Fill(surface.Bounds(), Style{Attr: Bold})
	b := frozenBuilder{limit: frozenRunBytes - 1}
	if err := b.freeze(surface.row(0)); !errors.Is(err, ErrCaptureLimit) {
		t.Fatalf("over-budget run: %v", err)
	}
	if cap(b.runs) != 0 {
		t.Fatalf("allocated room for %d runs before refusing the first", cap(b.runs))
	}
}

type drawableFunc struct {
	rows int
	draw func(View)
}

func (d drawableFunc) HeightForWidth(int) int { return d.rows }
func (d drawableFunc) Draw(v View)            { d.draw(v) }

func TestEachCaptureDrawingReleasesItsViewBeforeTheNext(t *testing.T) {
	const width = 128
	var previous View
	body := drawableFunc{rows: captureWindowCells/width + 1, draw: func(v View) {
		top := v.Visible().Min.Y
		if top == 0 {
			previous = v.Sub(Area(0, 0, 5, 1))
			previous.Text(0, 0, "first", Style{})
			return
		}
		v.Text(0, top, "other", Style{})
		if c, ok := previous.CellAt(0, 0); ok {
			t.Fatalf("earlier view reads %q from the next drawing", c.Content())
		}
	}}
	if _, err := Capture(CaptureConfig{Width: width, Content: body}); err != nil {
		t.Fatal(err)
	}
}
