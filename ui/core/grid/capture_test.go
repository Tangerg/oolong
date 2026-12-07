package grid_test

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type captureBlock struct {
	saved *grid.View
	paint bool
}

func (captureBlock) HeightForWidth(int) int { return 1 }
func (b captureBlock) Draw(v grid.View) {
	v.Text(0, 0, "中a", grid.Style{})
	if b.saved != nil {
		*b.saved = v
	}
	if b.paint {
		v.Paint(image.Rect(0, 0, 1, 1), 1, capturePainter{})
	}
}

type capturePainter struct{}

func (capturePainter) Paint(grid.PaintContext) error { return nil }
func (capturePainter) Erase(grid.PaintContext) error { return nil }

func TestCaptureReleasesDrawingAuthorityAndPreservesAtoms(t *testing.T) {
	var saved grid.View
	f, err := grid.Capture(grid.CaptureConfig{Content: captureBlock{saved: &saved}, Width: 4})
	testcheck.NoError(t, err)
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("capture view remained writable")
			}
		}()
		saved.Text(0, 0, "x", grid.Style{})
	}()
	rows, err := f.Rows(2)
	testcheck.NoError(t, err)
	if len(rows) != 2 || rows[0][0].Content() != "中" || rows[1][0].Content() != "a" {
		t.Fatalf("reflow=%+v", rows)
	}
	if _, err := f.Rows(1); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("narrow atom=%v", err)
	}
}

func TestCaptureRejectsNativePaintBeforePublication(t *testing.T) {
	if _, err := grid.Capture(grid.CaptureConfig{Content: captureBlock{paint: true}, Width: 4}); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("native paint=%v", err)
	}
}

func TestCaptureBudgetsTheOwnedDestinationOnce(t *testing.T) {
	const width = 256
	target := strings.Repeat("target", 512)
	block := content(1, func(view grid.View) {
		view.Text(0, 0, strings.Repeat("x", width), grid.Style{})
		view.Link(0, 0, width, target)
	})
	f, err := grid.Capture(grid.CaptureConfig{Width: width, Content: block, MaxBytes: 64 << 10})
	testcheck.NoError(t, err)
	rows, err := f.Rows(width)
	if err != nil || len(rows) != 1 || len(rows[0]) != width {
		t.Fatal("unexpected projection", err)
	}
	for _, cell := range rows[0] {
		if cell.Link != target {
			t.Fatal("lost hyperlink from frozen row")
		}
	}

	// Content taller than one drawing still pays for a destination once.
	const height = 1024
	tall := content(height, func(view grid.View) {
		visible := view.Visible()
		for y := visible.Min.Y; y < visible.Max.Y; y++ {
			view.Text(0, y, "x", grid.Style{})
			view.Link(0, y, 1, strings.Repeat(target, 16))
		}
	})
	if _, err := grid.Capture(grid.CaptureConfig{Width: width, Content: tall, MaxBytes: 200 << 10}); err != nil {
		t.Fatalf("tall capture charged its destination again: %v", err)
	}
}

func TestCaptureRefusesOversizedStringBeforeCopyingIt(t *testing.T) {
	target := strings.Repeat("a", 1<<16)
	b := content(1, func(v grid.View) {
		v.Link(0, 0, 1, target)
		if c, _ := v.CellAt(0, 0); c.Link != "" {
			t.Fatal("over-budget address was installed during drawing")
		}
	})
	if _, err := grid.Capture(grid.CaptureConfig{Content: b, Width: 1, MaxBytes: 1024}); !errors.Is(err, grid.ErrCaptureLimit) {
		t.Fatalf("oversized link: %v", err)
	}
	var typedNil *captureBlock
	if f, err := grid.Capture(grid.CaptureConfig{Content: typedNil, Width: 1}); err != nil || f.RowCount() != 0 {
		t.Fatalf("nil body produced content: %v, %v", f, err)
	}
}

// Content taller than a capture's scratch drawing still keeps every row exactly
// as one drawing of the whole would, and draws each row once.
func TestCaptureOfTallContentMatchesDrawingItWhole(t *testing.T) {
	const width, height = 160, 1200
	styles := []grid.Style{{}, {FG: grid.RGBColor(0x70, 0xC0, 0xFF)}, {Attr: grid.Bold}}
	var drawn []image.Rectangle
	draw := func(v grid.View) {
		visible := v.Visible()
		for y := visible.Min.Y; y < visible.Max.Y; y++ {
			x := v.Text(0, y, fmt.Sprintf("row %d 中 é ", y), styles[y%len(styles)])
			v.Text(x, y, "link", grid.Style{Attr: grid.Underline})
			v.Link(x, y, 4, fmt.Sprintf("https://example.test/%d", y%7))
		}
	}
	body := content(height, func(v grid.View) {
		drawn = append(drawn, v.Visible())
		draw(v)
	})
	frozen, err := grid.Capture(grid.CaptureConfig{Content: body, Width: width})
	testcheck.NoError(t, err)
	covered := make([]int, height)
	for _, rows := range drawn {
		for y := rows.Min.Y; y < rows.Max.Y; y++ {
			covered[y]++
		}
	}
	for y, times := range covered {
		if times != 1 {
			t.Fatalf("row %d drawn %d times across %d drawings", y, times, len(drawn))
		}
	}
	whole := grid.NewSurface(width, height)
	draw(whole.View())
	rows, err := frozen.Rows(width)
	testcheck.NoError(t, err)
	if len(rows) != height {
		t.Fatalf("captured %d rows, want %d", len(rows), height)
	}
	for y, row := range rows {
		want := whole.Row(y)
		for len(want) > 0 && want[len(want)-1] == (grid.Cell{}) {
			want = want[:len(want)-1]
		}
		if !slices.Equal(row, want) {
			t.Fatalf("row %d = %v, want %v", y, row, want)
		}
	}
}
