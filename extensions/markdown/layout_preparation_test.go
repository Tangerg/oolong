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
	"github.com/Tangerg/oolong/ui/core/persistent"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestPreparedLayoutRemainsImmutableAcrossWidthReplacement(t *testing.T) {
	body, err := markdown.Look{}.Renderer()(t.Context(), "alpha beta gamma", nil)
	if err != nil {
		t.Fatal(err)
	}
	doc := body.(*markdown.Snapshot)
	if err := doc.PrepareWidth(t.Context(), 5); err != nil {
		t.Fatalf("doc.PrepareWidth: %v", err)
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
		t.Fatalf("doc.PrepareWidth: %v", err)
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
					t.Errorf("doc.PrepareWidth: %v", err)
					return
				}
				rows := doc.Rows(width)
				var joined []string
				for _, row := range rows {
					joined = append(joined, row.Content.String())
					clear(row.Content)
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

func TestBlockRowsCannotMutatePreparedList(t *testing.T) {
	const width = 14
	const source = "- [wrapped text](https://example.test)\n  - child\n\n    ~~~\n    code line\n    ~~~"
	doc, prepared := prepareRevision(t, markdown.Look{Glyphs: markdown.Unicode()}.Incremental(), source, nil, width)
	item := doc.Blocks()[0]
	want := prepared.Rows(width)
	before := captured(t, doc, width)
	rows := item.Rows(width)
	if len(rows) == 0 || !reflect.DeepEqual(rows, want) {
		t.Fatalf("list block rows = %+v, want %+v", rows, want)
	}
	for i := range rows {
		clear(rows[i].Content)
		rows[i] = text.Row{}
	}
	if !reflect.DeepEqual(item.Rows(width), want) || !reflect.DeepEqual(prepared.Rows(width), want) {
		t.Fatal("editing block rows changed the list or its prepared snapshot")
	}
	if !reflect.DeepEqual(captured(t, doc, width), before) {
		t.Fatal("editing block rows changed how the list draws")
	}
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
		var line strings.Builder
		for _, cell := range row {
			line.WriteString(cell.Content())
		}
		out[index] = strings.TrimRight(line.String(), " ")
	}
	return out
}

func prepareRevision(t *testing.T, render markdown.IncrementalRenderer, source string, earlier *markdown.Snapshot, width int) (*markdown.Snapshot, text.SequenceProjector) {
	t.Helper()
	next, err := render(t.Context(), source, earlier)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if err := next.PrepareWidth(t.Context(), width); err != nil {
		t.Fatalf("next.PrepareWidth: %v", err)
	}
	layout, ready := next.PreparedLayout(width)
	if !ready {
		t.Fatal("missing prepared rows")
	}
	projection, ok := layout.(text.SequenceProjector)
	if !ok {
		t.Fatal("prepared Markdown layout does not share its rows")
	}
	return next, projection
}

func TestPreparedRowsAcrossSkippedRevisions(t *testing.T) {
	const width, paragraphs = 18, 100
	render := markdown.Look{}.Incremental()
	source := strings.Repeat("steady **paragraph** with wrap\n\n", paragraphs) + "some"
	first, earlier := prepareRevision(t, render, source, nil, width)
	old := earlier.Rows(width)
	middle, _ := prepareRevision(t, render, source+" more", first, width)
	last, current := prepareRevision(t, render, source+" more\n\nnew **tail**\n\nnext", middle, width)
	want := last.Rows(width)
	revised, before := current.RowSequence(width), earlier.RowSequence(width)
	if shared := text.SharedRows(revised, before); shared == 0 || shared >= before.Len() {
		t.Fatalf("revisions share %d of %d rows", shared, before.Len())
	}
	if !reflect.DeepEqual(rowsOf(revised), want) || !reflect.DeepEqual(rowsOf(before), old) {
		t.Fatal("a revision changed rows it shares")
	}
	edited := current.Rows(width)
	for i := range edited {
		if len(edited[i].Content) > 0 {
			edited[i].Content[0].Text = "changed"
			edited[i].Content = append(edited[i].Content, text.Span{Text: "extra"})
			if i+1 < len(edited) && !reflect.DeepEqual(edited[i+1], want[i+1]) {
				t.Fatalf("editing a row altered row %d", i+1)
			}
		}
	}
	if !reflect.DeepEqual(rowsOf(revised), want) {
		t.Fatal("caller edits changed prepared rows")
	}
	_, unrelated := prepareRevision(t, render, strings.Repeat("other\n\n", paragraphs), nil, width)
	narrow, _ := prepareRevision(t, render, source, first, width-1)
	for _, other := range []text.SequenceProjector{unrelated, narrow} {
		if n := text.SharedRows(revised, other.RowSequence(width-1)); n != 0 {
			t.Errorf("%d rows shared with an unrelated layout", n)
		}
	}
}

func TestSnapshotRowsAreItsPreparedRows(t *testing.T) {
	const width = 12
	doc, prepared := prepareRevision(t, markdown.Look{}.Incremental(), "alpha beta gamma\n\ndelta", nil, width)
	rows := doc.RowSequence(width)
	if rows.Len() == 0 || text.SharedRows(rows, prepared.RowSequence(width)) != rows.Len() {
		t.Fatal("a snapshot copied its prepared rows")
	}
	if !reflect.DeepEqual(rowsOf(rows), doc.Rows(width)) {
		t.Fatal("the shared rows differ from the owned ones")
	}
}

func rowsOf(rows persistent.Sequence[text.Row]) []text.Row {
	out := make([]text.Row, rows.Len())
	for i, row := range rows.From(0) {
		out[i] = row
	}
	return out
}

func TestPreparedTableSharesOnlyMatchingRows(t *testing.T) {
	const width = 28
	const header = "| animal | age |\n"
	const columns = "| --- | ---: |\n"
	const record = "| [cat](https://example.test/a) | 12 |\n"
	render := markdown.Look{}.Incremental()
	source := header + columns + strings.Repeat(record, 80)
	before, projection := prepareRevision(t, render, source, nil, width)
	rows := projection.RowSequence(width)
	for _, tc := range []struct {
		name, source string
		shared       int
	}{
		{"append", source + "| dog | 8 |", rows.Len()},
		// Only the header and its rule stay the same.
		{"link", strings.Replace(source, "/a", "/b", 1), 2},
		{"alignment", strings.Replace(source, "---:", ":---", 1), 0},
		{"wider", source + "| alligator | 12 |", 0},
		{"shorter", header + columns + strings.Repeat(record, 70), rows.Len() - 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, current := prepareRevision(t, render, tc.source, before, width)
			revised := current.RowSequence(width)
			n := text.SharedRows(revised, rows)
			whole, err := markdown.Render(t.Context(), tc.source, markdown.Look{})
			if err != nil {
				t.Fatal(err)
			}
			if n != tc.shared || !reflect.DeepEqual(rowsOf(revised), whole.Rows(width)) {
				t.Fatalf("retained %d rows, want %d and whole-render geometry", n, tc.shared)
			}
		})
	}
}
