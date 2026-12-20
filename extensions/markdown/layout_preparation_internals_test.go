package markdown

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

type layoutPreparationChild struct {
	heightCalls, rowCalls int
	height                int
	onHeight, onRows      func()
}

func (p *layoutPreparationChild) HeightForWidth(int) int {
	p.heightCalls++
	if p.onHeight != nil {
		p.onHeight()
	}
	return p.height
}

func (*layoutPreparationChild) Draw(view grid.View) {
	view.Text(0, 0, "child", grid.Style{})
}

func (p *layoutPreparationChild) Rows(int) []text.Row {
	p.rowCalls++
	if p.onRows != nil {
		p.onRows()
	}
	return []text.Row{{Content: text.Of("child", grid.Style{})}}
}

func TestDocumentMeasurementDoesNotPrepareAllTextRows(t *testing.T) {
	child := &layoutPreparationChild{height: 1 << 18}
	doc := &Snapshot{blocks: sequenceOf(Block{body: embeddedBody{child: child}})}
	if got := doc.HeightForWidth(20); got != child.height {
		t.Fatalf("height = %d, want %d", got, child.height)
	}
	surface := grid.NewSurface(20, 1)
	doc.Draw(surface.View())
	if child.heightCalls != 1 || child.rowCalls != 0 {
		t.Fatalf("measurement and clipped draw called child height %d times and rows %d times", child.heightCalls, child.rowCalls)
	}
	if _, ready := doc.PreparedLayout(20); ready {
		t.Fatal("geometry alone was reported as fully prepared")
	}
}

func TestWidthPreparationWarmsMeasurementAndRows(t *testing.T) {
	child := &layoutPreparationChild{height: 2}
	doc := &Snapshot{blocks: sequenceOf(Block{body: embeddedBody{child: child}})}
	if err := doc.PrepareWidth(t.Context(), 20); err != nil {
		t.Fatal(err)
	}
	prepared, ready := doc.PreparedLayout(20)
	if !ready || prepared == nil {
		t.Fatal("prepared width was not available")
	}
	for range 3 {
		if got := doc.HeightForWidth(20); got != 2 {
			t.Fatalf("height = %d", got)
		}
		rows := doc.Rows(20)
		if len(rows) != 2 || rows[0].Content.String() != "child" || rows[1].Content.String() != "" {
			t.Fatalf("rows = %+v", rows)
		}
		rows[0].Content[0].Text = "caller mutation"
		if _, err := grid.Capture(grid.CaptureConfig{Content: prepared, Width: 20}); err != nil {
			t.Fatal(err)
		}
	}
	if child.heightCalls != 1 || child.rowCalls != 1 {
		t.Fatalf("UI reads repeated preparation: height=%d rows=%d", child.heightCalls, child.rowCalls)
	}
	if err := doc.PrepareWidth(t.Context(), 12); err != nil {
		t.Fatal(err)
	}
	if _, ready := doc.PreparedLayout(20); ready {
		t.Fatal("the document retained a second width cache")
	}
	if _, ready := doc.PreparedLayout(12); !ready || child.heightCalls != 2 || child.rowCalls != 2 {
		t.Fatalf("new width not fully prepared: ready=%v height=%d rows=%d", ready, child.heightCalls, child.rowCalls)
	}
}

func TestCancelledLayoutPreparationNeverPublishesReadyRows(t *testing.T) {
	for _, phase := range []string{"admission", "geometry", "rows"} {
		t.Run(phase, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			cause := errors.New("preparation superseded")
			cancelPreparation := func() { cancel(cause) }
			child := &layoutPreparationChild{height: 1}
			switch phase {
			case "admission":
				cancelPreparation()
			case "geometry":
				child.onHeight = cancelPreparation
			case "rows":
				child.onRows = cancelPreparation
			}
			doc := &Snapshot{blocks: sequenceOf(Block{body: embeddedBody{child: child}})}
			if err := doc.PrepareWidth(ctx, 20); !errors.Is(err, cause) {
				t.Fatalf("preparation lost cancellation: %v", err)
			}
			if _, ready := doc.PreparedLayout(20); ready {
				t.Fatal("cancelled preparation published ready rows")
			}
			if phase == "admission" && (child.heightCalls != 0 || child.rowCalls != 0) {
				t.Fatal("cancelled admission invoked the child")
			}
			child.onHeight, child.onRows = nil, nil
			if err := doc.PrepareWidth(t.Context(), 20); err != nil {
				t.Fatal(err)
			}
			if _, ready := doc.PreparedLayout(20); !ready {
				t.Fatal("cancelled preparation poisoned a later request")
			}
		})
	}
}

func TestPreparedRowsAcrossSkippedRevisions(t *testing.T) {
	const width = 18
	render := Look{}.Incremental()
	prepare := func(source string, earlier *Snapshot) (*Snapshot, *documentLayout) {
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
		return next, layout.(*documentLayout)
	}
	source := strings.Repeat("steady **paragraph** with wrap\n\n", sequenceChunk) + "some"
	first, earlier := prepare(source, nil)
	old := earlier.Rows(width)
	middle, _ := prepare(source+" more", first)
	last, current := prepare(source+" more\n\nnew **tail**\n\nnext", middle)
	shared, tail := current.RowsSince(width, earlier)
	want := last.Rows(width)
	if shared == 0 || len(tail) == 0 || !reflect.DeepEqual(slices.Concat(old[:shared], tail), want) {
		t.Fatalf("rebuilt %d shared + %d new rows, want %d", shared, len(tail), len(want))
	}
	for i := range tail {
		if len(tail[i].Content) > 0 {
			tail[i].Content[0].Text = "changed"
			tail[i].Content = append(tail[i].Content, text.Span{Text: "extra"})
		}
	}
	if !reflect.DeepEqual(current.Rows(width), want) || !reflect.DeepEqual(earlier.Rows(width), old) {
		t.Fatal("caller edits changed prepared rows")
	}
	_, unrelated := prepare(strings.Repeat("other\n\n", sequenceChunk), nil)
	for _, other := range []text.Projector{unrelated, first.arrange(width - 1), nil} {
		if n, all := current.RowsSince(width, other); n != 0 || !reflect.DeepEqual(all, want) {
			t.Errorf("unexpected prefix of %d rows against an unrelated layout", n)
		}
	}
}
