package markdown_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestPreparedLayoutRemainsImmutableAcrossWidthReplacement(t *testing.T) {
	body, err := markdown.Look{}.Renderer()(t.Context(), "alpha beta gamma", nil)
	if err != nil {
		t.Fatal(err)
	}
	doc := body.(*markdown.Snapshot)
	if err := doc.PrepareWidth(t.Context(), 5); err != nil {
		t.Fatal(err)
	}
	prepared, ready := doc.PreparedLayout(5)
	if !ready {
		t.Fatal("cold fixture")
	}
	before := captured(t, prepared, 5)
	if got := captureText(before); !slices.Equal(got, []string{"alpha", "beta", "gamma"}) {
		t.Fatalf("prepared rows = %q", got)
	}
	if err := doc.PrepareWidth(t.Context(), 20); err != nil {
		t.Fatal(err)
	}
	if doc.HeightForWidth(20) != 1 || prepared.HeightForWidth(20) != 3 {
		t.Fatal("a retained layout changed its wrapping width")
	}
	if after := captured(t, prepared, 5); !reflect.DeepEqual(after, before) {
		t.Fatal("a later width changed the previously prepared capture")
	}
	clipped := grid.NewSurface(3, 3)
	prepared.Draw(clipped.View())
	if got := clipped.Rows(); !slices.Equal(got, []string{"alp", "bet", "gam"}) {
		t.Fatalf("prepared layout reflowed instead of clipping: %q", got)
	}
}

func TestPreparedRowsCanBeReadWhileAnotherWidthIsPrepared(t *testing.T) {
	body, err := markdown.Look{}.Renderer()(t.Context(), "alpha beta gamma", nil)
	if err != nil {
		t.Fatal(err)
	}
	doc := body.(*markdown.Snapshot)
	var workers sync.WaitGroup
	for _, width := range []int{5, 20} {
		workers.Go(func() {
			for range 20 {
				if err := doc.PrepareWidth(t.Context(), width); err != nil {
					t.Error(err)
					return
				}
				rows := doc.Rows(width)
				var joined []string
				for _, row := range rows {
					joined = append(joined, row.Content.String())
				}
				if got := strings.Join(joined, " "); got != "alpha beta gamma" {
					t.Errorf("width %d: %q", width, got)
					return
				}
			}
		})
	}
	workers.Wait()
}

func TestMeasurementKeepsReadyRowsAtTheSameWidth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		entered := make(chan chan struct{})
		var look markdown.Look
		look.RenderCode = func(context.Context, string, string) (grid.Drawable, error) {
			return measuringChild(func(int) int {
				resume := make(chan struct{})
				entered <- resume
				select {
				case <-resume:
				case <-t.Context().Done():
				}
				return 1
			}), nil
		}
		body, err := look.Renderer()(t.Context(), "~~~custom\ncontent\n~~~", nil)
		if err != nil {
			t.Fatal(err)
		}
		doc := body.(*markdown.Snapshot)
		const width = 20
		height := make(chan int, 1)
		go func() { height <- doc.HeightForWidth(width) }()
		resumeMeasure := <-entered
		prepared := make(chan error, 1)
		go func() { prepared <- doc.PrepareWidth(t.Context(), width) }()
		close(<-entered)
		if err := <-prepared; err != nil {
			t.Fatal(err)
		}
		before, ready := doc.PreparedLayout(width)
		if !ready {
			t.Fatal("width was never ready")
		}
		close(resumeMeasure)
		if got := <-height; got != 1 {
			t.Fatalf("height = %d, want 1", got)
		}
		if after, ready := doc.PreparedLayout(width); !ready || after != before {
			t.Fatal("measurement replaced the ready layout at its own width")
		}
	})
}

func captureText(rows [][]grid.Cell) []string {
	out := make([]string, len(rows))
	for index, row := range rows {
		var text strings.Builder
		for _, cell := range row {
			text.WriteString(cell.Content())
		}
		out[index] = strings.TrimRight(text.String(), " ")
	}
	return out
}

func TestPreparedRowsAcrossSkippedRevisions(t *testing.T) {
	const width, paragraphs = 18, 100
	render := markdown.Look{}.Incremental()
	prepare := func(source string, earlier *markdown.Snapshot, width int) (*markdown.Snapshot, text.IncrementalProjector) {
		t.Helper()
		next, err := render(t.Context(), source, earlier)
		if err != nil {
			t.Fatal(err)
		}
		if err := next.PrepareWidth(t.Context(), width); err != nil {
			t.Fatal(err)
		}
		layout, ready := next.PreparedLayout(width)
		if !ready {
			t.Fatal("missing prepared rows")
		}
		projection, ok := layout.(text.IncrementalProjector)
		if !ok {
			t.Fatal("prepared Markdown layout cannot project changed rows")
		}
		return next, projection
	}
	source := strings.Repeat("steady **paragraph** with wrap\n\n", paragraphs) + "some"
	first, earlier := prepare(source, nil, width)
	old := earlier.Rows(width)
	middle, _ := prepare(source+" more", first, width)
	last, current := prepare(source+" more\n\nnew **tail**\n\nnext", middle, width)
	shared, tail := current.RowsSince(width, earlier)
	want := last.Rows(width)
	if shared == 0 || len(tail) == 0 || !reflect.DeepEqual(slices.Concat(old[:shared], tail), want) {
		t.Fatalf("rebuilt %d shared + %d new rows, want %d", shared, len(tail), len(want))
	}
	for i := range tail {
		if len(tail[i].Content) > 0 {
			if !reflect.DeepEqual(tail[i], want[shared+i]) {
				t.Fatalf("editing an earlier row altered row %d", shared+i)
			}
			tail[i].Content[0].Text = "changed"
			tail[i].Content = append(tail[i].Content, text.Span{Text: "extra"})
		}
	}
	if !reflect.DeepEqual(current.Rows(width), want) || !reflect.DeepEqual(earlier.Rows(width), old) {
		t.Fatal("caller edits changed prepared rows")
	}
	_, unrelated := prepare(strings.Repeat("other\n\n", paragraphs), nil, width)
	_, narrower := prepare(source, first, width-1)
	for _, other := range []text.Projector{unrelated, narrower, nil} {
		if n, all := current.RowsSince(width, other); n != 0 || !reflect.DeepEqual(all, want) {
			t.Errorf("unexpected prefix of %d rows against an unrelated layout", n)
		}
	}
}
