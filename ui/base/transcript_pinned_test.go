package base_test

import (
	"context"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
)

type readyTranscriptBody struct {
	grid.Drawable
	prepared grid.Drawable
}

func (b *readyTranscriptBody) PrepareWidth(context.Context, int) error { return nil }
func (b *readyTranscriptBody) PreparedLayout(int) (grid.Drawable, bool) {
	return b.prepared, b.prepared != nil
}

func TestTranscriptLayoutPaintsItsStagedWidth(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	body := newCountedTextProjection("abcdef")
	item := transcriptAdd(t, model, body)
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 3, 2, 1)
	if !model.RevealBlock(item.ID()) || body.measurements != 1 {
		t.Errorf("revealing the committed block measured it %d times", body.measurements)
	}
	for _, width := range []int{1, 6} {
		target := grid.NewSurface(width, 2)
		model.Layout().Draw(target.View(), 0)
		first, _ := target.CellAt(0, 1)
		if first.Content() != "d" {
			t.Errorf("draw into width %d: second row starts with %q, want d", width, first.Content())
		}
	}
}

func TestTranscriptLayoutRetainsThePreparedPresentation(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	projection := transcriptBody("abcdef")
	source := &readyTranscriptBody{Drawable: transcriptBody("abcdef"), prepared: projection}
	item := transcriptAdd(t, model, source)
	transcriptCommit(t, transcriptScene(t, model), 3, 2, 1)
	source.prepared = nil
	layout := model.Layout()
	if model.Item(item.ID()).Body() != source || layout.Block(item.ID()) != projection {
		t.Error("live source and committed presentation were not resolved independently")
	}
	if rows := layout.Rows(0, 2); len(rows) != 2 || rows[1].Content.String() != "def" {
		t.Fatalf("selection lost the prepared text: %v", rows)
	}
}
