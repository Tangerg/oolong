package grid_test

import (
	"errors"
	"fmt"
	"image"
	"math"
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

func TestCaptureChargesLinksOnlyWhenTheClipOwnsAnAtom(t *testing.T) {
	target := strings.Repeat("unused", 200)
	body := content(1, func(v grid.View) {
		v.Text(0, 0, "中a", grid.Style{})
		v.Link(0, 0, 1, "first")
		v.Sub(grid.Area(1, 0, 1, 1)).Link(0, 0, 1, target)
		v.Link(1, 0, 2, "second")
	})
	frozen, err := grid.Capture(grid.CaptureConfig{Content: body, Width: 3, MaxBytes: 512})
	testcheck.NoError(t, err)
	rows, err := frozen.Rows(3)
	testcheck.NoError(t, err)
	if rows[0][0].Link != "first" || rows[0][1].Link != "first" || rows[0][2].Link != "second" {
		t.Fatalf("captured links = %+v", rows)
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
	cluster := "e" + strings.Repeat("\u0301", 1<<10)
	joined := content(1, func(v grid.View) {
		v.Text(0, 0, cluster, grid.Style{})
		v.Text(1, 0, "\u0301", grid.Style{})
		if c, _ := v.CellAt(0, 0); c.Content() != cluster {
			t.Fatal("over-budget join was built during drawing")
		}
	})
	if _, err := grid.Capture(grid.CaptureConfig{Content: joined, Width: 1, MaxBytes: 1024}); !errors.Is(err, grid.ErrCaptureLimit) {
		t.Fatalf("oversized join: %v", err)
	}
	clipped := content(1, func(v grid.View) {
		v.Text(0, 0, "e", grid.Style{})
		v.Sub(grid.Area(1, 0, 1, 1)).Text(0, 0, strings.Repeat("\u0301", 1024), grid.Style{})
	})
	if _, err := grid.Capture(grid.CaptureConfig{Content: clipped, Width: 2, MaxBytes: 1024}); !errors.Is(err, grid.ErrCaptureLimit) {
		t.Fatalf("oversized join measured outside the clip: %v", err)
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
			x := y % 3
			x += v.Text(x, y, fmt.Sprintf("row %d 中 é中 ", y), styles[y%len(styles)])
			x += v.Text(x, y, "👋", grid.Style{})
			x += v.Text(x, y, "\u200d", grid.Style{})
			v.Text(x, y, "link text", grid.Style{Attr: grid.Underline})
			v.Link(x, y, 4, fmt.Sprintf("https://example.test/%d", y%7))
			v.Fill(grid.Area(x+10, y, 3, 1), styles[1])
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
	// A narrower projection splits each row only between atoms.
	const narrow = 7
	pieces, err := frozen.Rows(narrow)
	testcheck.NoError(t, err)
	for y, row := range rows {
		var joined []grid.Cell
		for len(joined) < len(row) {
			if len(pieces) == 0 || len(pieces[0]) > narrow {
				t.Fatalf("row %d split into a piece wider than %d", y, narrow)
			}
			joined, pieces = append(joined, pieces[0]...), pieces[1:]
		}
		if !slices.Equal(joined, row) {
			t.Fatalf("row %d reflowed into %v, want %v", y, joined, row)
		}
	}
	if len(pieces) != 0 {
		t.Fatalf("%d pieces beyond the captured rows", len(pieces))
	}
}

// A capture keeps exactly what its budget admits: the budget it reports as
// stored is enough, and a byte less refuses it.
func TestCaptureRefusesWhatItCannotKeepWithinItsBudget(t *testing.T) {
	body := content(3, func(v grid.View) {
		for y := range 3 {
			x := v.Text(0, y, "plain 中 text", grid.Style{})
			x += v.Text(x, y, " styled", grid.Style{Attr: grid.Bold})
			v.Link(0, y, x, "https://example.test/budget")
		}
	})
	whole, err := grid.Capture(grid.CaptureConfig{Content: body, Width: 40})
	testcheck.NoError(t, err)
	stored := whole.StoredBytes()
	if _, err := grid.Capture(grid.CaptureConfig{Content: body, Width: 40, MaxBytes: stored}); err != nil {
		t.Fatalf("capture refused the %d bytes it keeps: %v", stored, err)
	}
	if _, err := grid.Capture(grid.CaptureConfig{Content: body, Width: 40, MaxBytes: stored - 1}); !errors.Is(err, grid.ErrCaptureLimit) {
		t.Fatalf("capture kept %d bytes within %d: %v", stored, stored-1, err)
	}
}

// A frozen row costs about its text, not a cell per column, so a reply far wider
// and taller than one screen fits a budget its cells alone would exceed.
func TestCaptureKeepsAboutItsTextRatherThanACellPerColumn(t *testing.T) {
	const width, height = 200, 400
	style := grid.Style{FG: grid.RGBColor(0x70, 0xC0, 0xFF)}
	body := content(height, func(v grid.View) {
		visible := v.Visible()
		for y := visible.Min.Y; y < visible.Max.Y; y++ {
			v.Text(0, y, strings.Repeat("x", width), style)
		}
	})
	frozen, err := grid.Capture(grid.CaptureConfig{Content: body, Width: width, MaxBytes: 1 << 20})
	testcheck.NoError(t, err)
	if stored := frozen.StoredBytes(); stored > 2*width*height {
		t.Fatalf("kept %d bytes for %d bytes of text", stored, width*height)
	}
}

func TestCaptureRequiresARepresentableWindow(t *testing.T) {
	body := content(1, nil)
	for _, width := range []int{0, -1, grid.MaxTerminalCells + 1, math.MaxInt} {
		if _, err := grid.Capture(grid.CaptureConfig{Width: width, Content: body}); !errors.Is(err, grid.ErrInvalidTerminalSize) {
			t.Errorf("width %d = %v, want ErrInvalidTerminalSize", width, err)
		}
	}
}

func TestCapturePreservesBothUnsupportedPaintAndOversizedLinks(t *testing.T) {
	for _, paintFirst := range []bool{false, true} {
		body := content(1, func(v grid.View) {
			paint := func() { v.Paint(v.Bounds(), 1, capturePainter{}) }
			if paintFirst {
				paint()
			}
			v.Link(0, 0, 1, strings.Repeat("x", 513))
			if !paintFirst {
				paint()
			}
		})
		frozen, err := grid.Capture(grid.CaptureConfig{Width: 1, MaxBytes: 512, Content: body})
		if frozen.RowCount() != 0 || !errors.Is(err, grid.ErrCaptureLimit) || !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("paint first %t returned %d rows and %v, want both refusals", paintFirst, frozen.RowCount(), err)
		}
	}
}
