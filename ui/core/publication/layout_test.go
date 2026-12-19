package publication_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type layoutBody struct {
	width     int
	projected *block
}

func (*layoutBody) Draw(grid.View)         { panic("captured the mutable body") }
func (*layoutBody) HeightForWidth(int) int { panic("measured the mutable body") }
func (b *layoutBody) PrepareWidth(_ context.Context, width int) error {
	b.width = width
	b.projected = &block{rows: width}
	return nil
}

func (b *layoutBody) PreparedLayout(width int) (grid.Drawable, bool) {
	return b.projected, b.width == width
}

func TestCapturePinsTheProjectionAtThePublisherWidth(t *testing.T) {
	canvas := grid.NewSurface(4, 1)
	p := newPublisher(t, publication.Config{Viewport: canvas})
	body := new(layoutBody)
	if _, refusal := p.TryPublish(body); !errors.Is(refusal, publication.ErrLayoutNotReady) {
		t.Fatal("cold layout accepted")
	}
	testcheck.NoError(t, body.PrepareWidth(t.Context(), 4))
	first, err := p.TryPublish(body)
	testcheck.NoError(t, err)
	canvas.Resize(7, 1)
	if _, refusal := p.TryPublish(body); !errors.Is(refusal, publication.ErrLayoutNotReady) {
		t.Fatal("previous width accepted after resize")
	}
	testcheck.NoError(t, body.PrepareWidth(t.Context(), 7))
	second, err := p.TryPublish(body)
	testcheck.NoError(t, err)
	captures := p.Prepare().Contents()
	if first.Snapshot().ID != 1 || second.Snapshot().ID != 2 || len(captures) != 2 || captures[0].RowCount() != 4 || captures[1].RowCount() != 7 {
		t.Fatalf("receipts %+v, %+v, captures %v", first.Snapshot(), second.Snapshot(), captures)
	}
}

func TestInvalidViewportWidthCannotRequestPreparation(t *testing.T) {
	view := grid.NewSurface(0, 0)
	publisher := newPublisher(t, publication.Config{Viewport: view})
	for _, width := range []int{0, grid.MaxTerminalCells + 1} {
		view.Resize(width, 0)
		if _, err := publisher.TryPublish(new(layoutBody)); !errors.Is(err, grid.ErrInvalidTerminalSize) {
			t.Errorf("width %d: %v, want ErrInvalidTerminalSize before layout", width, err)
		}
	}
}
