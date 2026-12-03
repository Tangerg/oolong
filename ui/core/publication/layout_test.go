package publication_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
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
	if err := body.PrepareWidth(t.Context(), 4); err != nil {
		t.Fatal(err)
	}
	first, err := p.TryPublish(body)
	if err != nil {
		t.Fatal(err)
	}
	canvas.Resize(7, 1)
	if _, refusal := p.TryPublish(body); !errors.Is(refusal, publication.ErrLayoutNotReady) {
		t.Fatal("previous width accepted after resize")
	}
	if prepareErr := body.PrepareWidth(t.Context(), 7); prepareErr != nil {
		t.Fatal(prepareErr)
	}
	second, err := p.TryPublish(body)
	if err != nil {
		t.Fatal(err)
	}
	captures := p.Prepare().Contents()
	if first.Snapshot().ID != 1 || second.Snapshot().ID != 2 || len(captures) != 2 || captures[0].RowCount() != 4 || captures[1].RowCount() != 7 {
		t.Fatalf("receipts %+v, %+v, captures %v", first.Snapshot(), second.Snapshot(), captures)
	}
}
