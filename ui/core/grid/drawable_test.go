package grid_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// coldBody becomes ready at one width only after PrepareWidth completes it.
type coldBody struct {
	captureBlock
	prepared int
}

func (b *coldBody) PrepareWidth(ctx context.Context, width int) error {
	if err := context.Cause(ctx); err != nil {
		return err
	}
	b.prepared = width
	return nil
}

func (b *coldBody) PreparedLayout(width int) (grid.Drawable, bool) {
	if width != b.prepared {
		return nil, false
	}
	return &b.captureBlock, true
}

func TestWidthPreparationReachesOnlyBodiesThatHaveIt(t *testing.T) {
	var absent *coldBody
	if body, ready := grid.PreparedLayout(absent, 40); !ready || !grid.IsNilDrawable(body) {
		t.Fatal("a typed nil body needs no layout")
	}
	testcheck.NoError(t, grid.PrepareWidth(t.Context(), absent, 40))

	cold := new(coldBody)
	if _, ready := grid.PreparedLayout(cold, 40); ready {
		t.Fatal("an unprepared width read as ready")
	}
	testcheck.NoError(t, grid.PrepareWidth(t.Context(), cold, 40))
	if layout, ready := grid.PreparedLayout(cold, 40); !ready || layout != &cold.captureBlock {
		t.Fatalf("prepared width = %v, %v", layout, ready)
	}
	if _, ready := grid.PreparedLayout(cold, 41); ready {
		t.Fatal("preparing one width readied another")
	}

	plain := new(captureBlock)
	if layout, ready := grid.PreparedLayout(plain, 40); !ready || layout != plain {
		t.Fatal("a body without width preparation is not its own projection")
	}
	cancelled, cancel := context.WithCancelCause(t.Context())
	failure := errors.New("stopped")
	cancel(failure)
	if err := grid.PrepareWidth(cancelled, plain, 40); !errors.Is(err, failure) {
		t.Fatalf("cancelled preparation of a plain body = %v", err)
	}
	if err := grid.PrepareWidth(cancelled, cold, 41); !errors.Is(err, failure) || cold.prepared != 40 {
		t.Fatalf("cancelled preparation = %v, prepared width %d", err, cold.prepared)
	}
}
