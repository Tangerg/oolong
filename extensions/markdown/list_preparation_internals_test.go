package markdown

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/uitest/drawtest"
)

type listPreparationChild struct {
	heightCalls, rowCalls atomic.Int64
	onHeight, onRows      func()
}

func (p *listPreparationChild) HeightForWidth(int) int {
	p.heightCalls.Add(1)
	if p.onHeight != nil {
		p.onHeight()
	}
	return 1
}

func (*listPreparationChild) Draw(view grid.View) {
	view.Text(0, 0, "x", grid.Style{})
}

func (p *listPreparationChild) Rows(int) []text.Row {
	p.rowCalls.Add(1)
	if p.onRows != nil {
		p.onRows()
	}
	return []text.Row{{Content: text.Of("x", grid.Style{})}}
}

func TestPreparedListsRetainGeometryAcrossSourceWidths(t *testing.T) {
	for _, source := range []struct{ name, text string }{
		{"unordered", "- ```custom\n  x\n  ```\n"},
		{"ordered", "1. ```custom\n   x\n   ```\n"},
		{"nested", "- outer\n  1. nested\n     - ```custom\n       x\n       ```\n"},
		{"quoted", "> - ```custom\n>   x\n>   ```\n"},
	} {
		for _, reader := range []string{"snapshot", "retained block"} {
			t.Run(source.name+"/"+reader, func(t *testing.T) {
				child := &listPreparationChild{}
				look := Look{Glyphs: Glyphs{Bullet: "•", Bar: "│"}}
				look.RenderCode = func(context.Context, string, string) (grid.Drawable, error) { return child, nil }
				first := mustRender(t, source.text, look)
				if err := first.PrepareWidth(t.Context(), 20); err != nil {
					t.Fatalf("first.PrepareWidth: %v", err)
				}
				prepared, ready := first.PreparedLayout(20)
				if !ready {
					t.Fatal("prepared list is unavailable")
				}
				height := prepared.HeightForWidth(20)
				before := drawtest.Capture(t, 20, height, prepared.Draw)
				if reader == "retained block" {
					first.Blocks()[0].Rows(10)
				} else if err := first.PrepareWidth(t.Context(), 10); err != nil {
					t.Fatalf("first.PrepareWidth: %v", err)
				}
				if child.heightCalls.Load() != 2 || child.rowCalls.Load() != 2 {
					t.Fatalf("two widths prepared height %d times and rows %d times", child.heightCalls.Load(), child.rowCalls.Load())
				}
				if after := drawtest.Capture(t, 20, height, prepared.Draw); after != before {
					t.Fatal("another width changed the retained drawing")
				}
				if _, err := grid.Capture(grid.CaptureConfig{Content: prepared, Width: 20}); err != nil {
					t.Fatalf("grid.Capture: %v", err)
				}
				if child.heightCalls.Load() != 2 || child.rowCalls.Load() != 2 {
					t.Fatalf("retained drawing repeated preparation: height=%d rows=%d", child.heightCalls.Load(), child.rowCalls.Load())
				}
			})
		}
	}
}

func TestListPreparationObservesCancellationBetweenChildren(t *testing.T) {
	for _, phase := range []string{"geometry", "rows"} {
		t.Run(phase, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			cause := errors.New("nested preparation superseded")
			cancelPreparation := func() { cancel(cause) }
			child := &listPreparationChild{}
			if phase == "geometry" {
				child.onHeight = cancelPreparation
			} else {
				child.onRows = cancelPreparation
			}
			var look Look
			look.RenderCode = func(context.Context, string, string) (grid.Drawable, error) { return child, nil }
			doc := mustRender(t, "- outer\n\n  1. ```custom\n     first\n     ```\n\n     ```custom\n     second\n     ```\n", look)
			if err := doc.PrepareWidth(ctx, 20); !errors.Is(err, cause) {
				t.Fatalf("preparation lost cancellation: %v", err)
			}
			if _, ready := doc.PreparedLayout(20); ready {
				t.Fatal("canceled list preparation published a ready tree")
			}
			if phase == "geometry" {
				if child.heightCalls.Load() != 1 || child.rowCalls.Load() != 0 {
					t.Fatalf("canceled geometry continued: height=%d rows=%d", child.heightCalls.Load(), child.rowCalls.Load())
				}
			} else if child.heightCalls.Load() != 2 || child.rowCalls.Load() != 1 {
				t.Fatalf("canceled projection continued: height=%d rows=%d", child.heightCalls.Load(), child.rowCalls.Load())
			}
			child.onHeight, child.onRows = nil, nil
			if err := doc.PrepareWidth(t.Context(), 20); err != nil {
				t.Fatal(err)
			}
			if _, ready := doc.PreparedLayout(20); !ready {
				t.Fatal("canceled preparation poisoned a later request")
			}
		})
	}
}

func TestListMeasurementDoesNotMaterializeItsTextExtent(t *testing.T) {
	child := &layoutPreparationChild{height: 1 << 18}
	var look Look
	look.RenderCode = func(context.Context, string, string) (grid.Drawable, error) { return child, nil }
	doc := mustRender(t, "- ```custom\n  x\n  ```\n", look)
	if got := doc.HeightForWidth(20); got != child.height {
		t.Fatalf("height=%d, want %d", got, child.height)
	}
	doc.Draw(grid.NewSurface(20, 1).View())
	if child.heightCalls != 1 || child.rowCalls != 0 {
		t.Fatalf("clipped list prepared height %d times and rows %d times", child.heightCalls, child.rowCalls)
	}
}

func TestPreparedListCanBeDrawnWhileAnotherWidthIsPrepared(t *testing.T) {
	child := &listPreparationChild{}
	var look Look
	look.RenderCode = func(context.Context, string, string) (grid.Drawable, error) { return child, nil }
	doc := mustRender(t, "- ```custom\n  x\n  ```\n", look)
	if err := doc.PrepareWidth(t.Context(), 20); err != nil {
		t.Fatalf("doc.PrepareWidth: %v", err)
	}
	prepared, ready := doc.PreparedLayout(20)
	if !ready {
		t.Fatal("prepared list is unavailable")
	}
	want := drawtest.Capture(t, 20, prepared.HeightForWidth(20), prepared.Draw)
	if err := doc.PrepareWidth(t.Context(), 10); err != nil {
		t.Fatalf("doc.PrepareWidth: %v", err)
	}
	var workers sync.WaitGroup
	workers.Go(func() {
		for range 20 {
			if err := doc.PrepareWidth(t.Context(), 10); err != nil {
				t.Errorf("doc.PrepareWidth: %v", err)
				return
			}
		}
	})
	workers.Go(func() {
		for range 20 {
			if got := drawtest.Capture(t, 20, prepared.HeightForWidth(20), prepared.Draw); got != want {
				t.Error("concurrent preparation changed retained drawing")
				return
			}
		}
	})
	workers.Wait()
	if child.heightCalls.Load() != 2 || child.rowCalls.Load() != 2 {
		t.Fatalf("concurrent drawing repeated preparation: height=%d rows=%d", child.heightCalls.Load(), child.rowCalls.Load())
	}
}
