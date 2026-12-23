package base_test

import (
	"errors"
	"image"
	"math"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/persistent"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestTranscriptPreservesTabAtomsAcrossSearchSelectionAndReflow(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, model, transcriptBody("\t🏻X"))
	root := transcriptScene(t, model)
	surface := transcriptCommit(t, root, 6, 3, 1)
	projection := model.Layout()
	rows := projection.Rows(0, projection.Height())
	if len(rows) != 2 || rows[1].Content.Width() != 5 {
		t.Fatalf("wrapped rows = %+v", rows)
	}
	for _, expected := range []struct {
		column, width int
		content       string
	}{{2, 2, "🏻"}, {4, 1, "X"}} {
		cell, ok := surface.CellAt(expected.column, 1)
		if !ok || cell.Content() != expected.content || cell.Width() != expected.width {
			t.Fatalf("cell (%d, 1) = %q/%d, want %q/%d", expected.column, cell.Content(), cell.Width(), expected.content, expected.width)
		}
	}
	for _, expected := range []struct {
		query         string
		column, width int
	}{{"🏻", 2, 2}, {"X", 4, 1}} {
		result, err := base.Scan(t.Context(), base.ScanConfig{Query: expected.query, Rows: rows})
		want := []base.Match{{Row: 1, Spans: []base.Span{{Col: expected.column, Width: expected.width}}}}
		if err != nil || !reflect.DeepEqual(result.Matches, want) {
			t.Fatalf("search %q = %+v, %v; want %+v", expected.query, result.Matches, err, want)
		}
	}
	selected, ok := projection.Hit(base.Point{Row: 1, Col: 2})
	if !ok || selected.Start.Position.Byte != 8 || selected.End.Position.Byte != 12 {
		t.Fatalf("modifier hit = %+v, %v", selected, ok)
	}
	if continuation, ok := projection.Hit(base.Point{Row: 1, Col: 3}); !ok || continuation != selected {
		t.Fatalf("modifier continuation = %+v, %v; want %+v", continuation, ok, selected)
	}
	if !model.Selection().SelectWord(projection, base.Point{Row: 1, Col: 3}) {
		t.Fatal("modifier was reclassified as its neighboring space")
	}
	if got, err := model.Selection().Text(projection); err != nil || got != "🏻" {
		t.Fatalf("selected modifier = %q, %v", got, err)
	}
	if got, err := model.Selection().RectsIn(projection, projection.StartRow(), projection.EndRow()); err != nil || !reflect.DeepEqual(got, []image.Rectangle{image.Rect(2, 1, 4, 2)}) {
		t.Fatalf("modifier rectangle = %v, %v", got, err)
	}
	rows[1].Content[0].Text = "changed"
	if got := projection.Rows(1, 1)[0].Content; got.Width() != 5 || got.String() != "  🏻X" {
		t.Fatalf("caller changed committed row: %q/%d", got.String(), got.Width())
	}
	for sequence, expected := range []struct {
		width int
		start base.Point
	}{{5, base.Point{Row: 2}}, {12, base.Point{Col: 8}}} {
		transcriptCommit(t, root, expected.width, 3, uint64(sequence+2))
		reflowed := model.Layout()
		if got, ok := reflowed.Caret(selected.Start); !ok || got != expected.start {
			t.Fatalf("width %d caret = %+v, %v; want %+v", expected.width, got, ok, expected.start)
		}
		if got, err := model.Selection().Text(reflowed); err != nil || got != "🏻" {
			t.Fatalf("width %d copied modifier = %q, %v", expected.width, got, err)
		}
		want := []image.Rectangle{image.Rect(expected.start.Col, expected.start.Row, expected.start.Col+2, expected.start.Row+1)}
		if got, err := model.Selection().RectsIn(reflowed, reflowed.StartRow(), reflowed.EndRow()); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("width %d modifier rectangle = %v, %v; want %v", expected.width, got, err, want)
		}
	}
}

func TestTranscriptSelectionChecksTheContentsBetweenItsEndpoints(t *testing.T) {
	for _, middleChanges := range []bool{false, true} {
		m := transcriptModel(t, base.TranscriptConfig{})
		clipped := text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of("clipped", grid.Style{})}})
		transcriptAdd(t, m, clipped)
		transcriptAdd(t, m, transcriptBody("a"))
		if middleChanges {
			transcriptAdd(t, m, clipped)
		} else {
			transcriptAdd(t, m, transcriptBody("keep"))
		}
		transcriptAdd(t, m, transcriptBody("z"))
		root := transcriptScene(t, m)
		transcriptCommit(t, root, 10, 5, 1)
		before := m.Layout()
		a, _ := before.Hit(base.Point{Row: 1})
		z, _ := before.Hit(base.Point{Row: 3})
		m.Selection().Set(m.Layout(), base.TextRange{Start: z.End, End: a.Start})
		transcriptCommit(t, root, 3, 5, 2)
		after := m.Layout()
		got, err := m.Selection().Text(after)
		rects, rectErr := m.Selection().RectsIn(after, after.StartRow(), after.EndRow())
		if middleChanges {
			_, offscreen := m.Selection().RectsIn(after, 0, 1)
			if !errors.Is(err, base.ErrStaleSelection) || !errors.Is(rectErr, base.ErrStaleSelection) || !errors.Is(offscreen, base.ErrStaleSelection) {
				t.Errorf("changed interior copied %q (%v) and highlighted %v (%v)", got, err, rects, rectErr)
			}
		} else if err != nil || rectErr != nil || got != "a\nkeep\nz" || len(rects) != 4 {
			t.Errorf("change outside selection invalidated %q (%v), rectangles %v (%v)", got, err, rects, rectErr)
		}
	}
}

func TestTranscriptSelectionResolvesOnlyTheRequestedRows(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	for _, body := range []string{"a", "b\nc", "d"} {
		transcriptAdd(t, m, transcriptBody(body))
	}
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 4, 4, 1)
	l := m.Layout()
	first, _ := l.Hit(base.Point{})
	last, _ := l.Hit(base.Point{Row: 3})
	s := m.Selection()
	s.Set(l, base.TextRange{Start: first.Start, End: last.End})
	for _, window := range [][2]int{{math.MinInt, math.MaxInt}, {1, 3}, {2, 3}, {4, math.MaxInt}, {3, 1}} {
		var want []image.Rectangle
		for row := range 4 {
			if row >= window[0] && row < window[1] {
				want = append(want, image.Rect(0, row, 1, row+1))
			}
		}
		got, err := s.RectsIn(l, window[0], window[1])
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("rows %v highlighted %v (%v), want %v", window, got, err, want)
		}
	}
}

func TestTranscriptRangeRefusesAnUnavailableInteriorRevision(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, transcriptBody("a"))
	middle := transcriptAdd(t, m, &measuredTranscriptBlock{rows: 1})
	transcriptAdd(t, m, transcriptBody("z"))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 4, 3, 1)
	before := m.Layout()
	a, _ := before.Hit(base.Point{})
	z, _ := before.Hit(base.Point{Row: 2})
	var s base.Selection
	s.Begin(a.Start)
	if !s.Extend(before, z.End) {
		t.Fatal("selection did not reach the last block")
	}
	if err := m.Replace(middle.ID(), &measuredTranscriptBlock{rows: 1}); err != nil {
		t.Fatal(err)
	}
	transcriptCommit(t, root, 4, 3, 2)
	if _, err := s.Text(m.Layout()); !errors.Is(err, base.ErrStaleSelection) || s.Extend(m.Layout(), a.Start) {
		t.Fatalf("accepted a replaced non-text interior after %v", err)
	}
	if !s.Set(m.Layout(), base.TextRange{Start: a.Start, End: z.End}) {
		t.Fatal("could not establish a fresh range from the surviving endpoints")
	}
	if copied, err := s.Text(m.Layout()); copied != "a\nz" || err != nil {
		t.Fatalf("copied %q (%v)", copied, err)
	}
}

type boundaryProjection struct{}

func (boundaryProjection) HeightForWidth(int) int { return 1 }

func (boundaryProjection) content(width int) text.Line {
	return text.Line{{Text: " "}, {Text: "🏻", BreakBefore: width >= 4}}
}

func (p boundaryProjection) Draw(view grid.View) {
	width, _ := view.Size()
	p.content(width).Draw(view, 0, 0)
}

func (p boundaryProjection) Rows(width int) []text.Row {
	return []text.Row{{Content: p.content(width)}}
}

func TestTranscriptRejectsChangedAtomBoundariesWithEqualCopiedBytes(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, model, boundaryProjection{})
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 2, 1, 1)
	before := model.Layout()
	selected, ok := before.Hit(base.Point{})
	if !ok {
		t.Fatal("missing initial display atom")
	}
	model.Selection().Set(model.Layout(), selected)
	transcriptCommit(t, root, 4, 1, 2)
	after := model.Layout()
	if before.Rows(0, 1)[0].Content.String() != after.Rows(0, 1)[0].Content.String() {
		t.Fatal("fixture changed copied text")
	}
	if _, ok := after.Caret(selected.Start); ok {
		t.Fatal("changed atom boundaries accepted an earlier projection's point")
	}
	if copied, err := model.Selection().Text(after); !errors.Is(err, base.ErrStaleSelection) {
		t.Fatalf("changed atom boundaries copied %q: %v", copied, err)
	}
}

type projectedRows []text.Row

func (rows projectedRows) HeightForWidth(int) int { return len(rows) }
func (rows projectedRows) Rows(int) []text.Row    { return rows }
func (rows projectedRows) Draw(view grid.View) {
	for i, row := range rows {
		row.Content.Draw(view, row.Offset, i)
	}
}

func TestTranscriptSearchAndCopyAgreeAtBlockBoundaries(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, transcriptBody("first"))
	fragment := projectedRows{
		{Joined: true, Gap: " ", Content: text.Of("next", grid.Style{})},
		{Joined: true, Gap: " ", Content: text.Of("word", grid.Style{})},
	}
	transcriptAdd(t, m, fragment)
	transcriptCommit(t, transcriptScene(t, m), 10, 3, 1)
	l := m.Layout()
	rows := l.Rows(0, l.Height())
	const copied = "first\nnext word"
	if l.Text() != copied || text.JoinRows(rows) != copied {
		t.Errorf("copied %q and projected %q, want %q", l.Text(), text.JoinRows(rows), copied)
	}
	match, err := base.Scan(t.Context(), base.ScanConfig{Query: copied, Rows: rows})
	if err != nil || len(match.Matches) != 1 || len(match.Matches[0].Spans) != 3 {
		t.Errorf("search for copied text = %v, %v", match, err)
	}
	if !fragment[0].Joined || fragment[0].Gap != " " || !l.Rows(2, 1)[0].Joined {
		t.Fatal("starting a block changed its producer or severed a soft wrap inside a row window")
	}
}

func TestTranscriptCaretResolvesBothSidesOfEmptyJoinedRows(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, projectedRows{
		{Content: text.Of("a", grid.Style{})},
		{Joined: true},
		{Joined: true},
		{Joined: true, Offset: 3, Content: text.Of("b", grid.Style{})},
		{},
	})
	transcriptCommit(t, transcriptScene(t, m), 8, 5, 1)
	l := m.Layout()
	hit, ok := l.Hit(base.Point{})
	if !ok {
		t.Fatal("missing first row")
	}
	point := hit.End
	for _, query := range []struct {
		affinity text.Affinity
		want     base.Point
	}{{text.Backward, base.Point{Col: 1}}, {text.Forward, base.Point{Row: 3, Col: 3}}} {
		point.Position.Affinity = query.affinity
		if got, found := l.Caret(point); !found || got != query.want {
			t.Errorf("affinity %v = %v (%v), want %v", query.affinity, got, found, query.want)
		}
	}
}

func TestTranscriptHighlightSaturatesAProjectedColumn(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, projectedRows{{Content: text.Of("中", grid.Style{}), Offset: math.MaxInt - 1}})
	transcriptCommit(t, transcriptScene(t, m), 4, 1, 1)
	l := m.Layout()
	hit, ok := l.Hit(base.Point{Col: math.MaxInt - 1})
	if !ok || !m.Selection().Set(l, hit) {
		t.Fatal("missing wide atom at the last addressable column")
	}
	got, err := m.Selection().RectsIn(l, 0, 1)
	want := []image.Rectangle{image.Rect(math.MaxInt-1, 0, math.MaxInt, 1)}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("highlight %v (%v), want %v", got, err, want)
	}
}

func TestTranscriptAcceptsSearchAtTheProjectedColumnBoundaries(t *testing.T) {
	for _, offset := range []int{-1, math.MaxInt - 1} {
		m := transcriptModel(t, base.TranscriptConfig{})
		transcriptAdd(t, m, projectedRows{{Content: text.Of("中", grid.Style{}), Offset: offset}})
		transcriptCommit(t, transcriptScene(t, m), 4, 1, 1)
		l := m.Layout()
		result, err := base.Scan(t.Context(), base.ScanConfig{Rows: l.Rows(0, 1), Query: "中"})
		if err != nil {
			t.Fatal(err)
		}
		if err := m.SetMatches(l, result.Matches); err != nil {
			t.Errorf("transcript refused its own column %d search: %v", offset, err)
		}
		want := []base.Match{{Spans: []base.Span{{Col: max(offset, 0), Width: 1}}}}
		if !reflect.DeepEqual(result.Matches, want) {
			t.Errorf("column %d produced %+v, want %+v", offset, result.Matches, want)
		}
	}
}

// revisedRows keeps separate rows for a narrow and a wide layout.
type revisedRows struct{ narrow, wide persistent.Sequence[text.Row] }

func (r revisedRows) HeightForWidth(width int) int { return r.RowSequence(width).Len() }

func (r revisedRows) RowSequence(width int) persistent.Sequence[text.Row] {
	if width > 10 {
		return r.wide
	}
	return r.narrow
}

func (r revisedRows) Rows(width int) []text.Row {
	rows := make([]text.Row, r.HeightForWidth(width))
	for i, row := range r.RowSequence(width).From(0) {
		rows[i] = row.Clone()
	}
	return rows
}

func (r revisedRows) Draw(view grid.View) {
	width, _ := view.Size()
	projectedRows(r.Rows(width)).Draw(view)
}

func keepRows(rows persistent.Sequence[text.Row], kept int, tail ...text.Row) persistent.Sequence[text.Row] {
	next := rows.Keep(kept)
	next.Append(tail...)
	return next.Sequence()
}

func TestTranscriptReadersCanFirstAccessAnEarlierRevisionTogether(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	first := keepRows(persistent.Sequence[text.Row]{}, 0, text.Row{Content: text.Of("a", grid.Style{})}, text.Row{})
	item := transcriptAdd(t, m, revisedRows{narrow: first})
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 8, 4, 1)
	next := revisedRows{narrow: keepRows(first, 2, text.Row{Content: text.Of("猫", grid.Style{})})}
	if err := m.Replace(item.ID(), next); err != nil {
		t.Fatal(err)
	}
	transcriptCommit(t, root, 8, 4, 2)
	previous := m.Layout()
	if err := m.Replace(item.ID(), transcriptBody("later")); err != nil {
		t.Fatal(err)
	}
	transcriptCommit(t, root, 8, 4, 3)
	var readers sync.WaitGroup
	for range 8 {
		readers.Go(func() {
			if got := previous.Text(); got != "a\n\n猫" {
				t.Errorf("earlier text = %q", got)
			}
		})
		readers.Go(func() {
			hit, ok := previous.Hit(base.Point{Row: 2})
			if !ok || hit.End.Position.Byte != len("猫") {
				t.Errorf("earlier hit = %+v, ok = %v", hit, ok)
			}
		})
	}
	readers.Wait()
}

func TestTranscriptReplacesPartialLogicalLines(t *testing.T) {
	beta := text.Row{Joined: true, Content: text.Of("beta", grid.Style{})}
	first := keepRows(persistent.Sequence[text.Row]{}, 0,
		text.Row{Content: text.Of("first", grid.Style{})},
		text.Row{Content: text.Of("alpha", grid.Style{})},
		beta,
	)
	m := transcriptModel(t, base.TranscriptConfig{})
	item := transcriptAdd(t, m, revisedRows{narrow: first})
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 10, 4, 1)
	initial := m.Layout()
	for i, tc := range []struct {
		tail projectedRows
		want string
	}{
		{projectedRows{{Content: text.Of("third", grid.Style{})}}, "first\nalpha\nthird"},
		{projectedRows{{Joined: true, Gap: " ", Content: text.Of("word", grid.Style{})}}, "first\nalpha word"},
		{nil, "first\nalpha"},
		{projectedRows{beta}, "first\nalphabeta"},
	} {
		updated := revisedRows{narrow: keepRows(first, 2, tc.tail...)}
		if err := m.Replace(item.ID(), updated); err != nil {
			t.Fatal(err)
		}
		transcriptCommit(t, root, 10, 4, uint64(i+2))
		l := m.Layout()
		from, _ := l.Hit(base.Point{})
		to, _ := l.Hit(base.Point{Row: l.Height() - 1, Col: updated.narrow.At(l.Height()-1).Content.Width() - 1})
		if !m.Selection().Set(l, base.TextRange{Start: from.Start, End: to.End}) {
			t.Fatal("could not select revised text")
		}
		selected, err := m.Selection().Text(l)
		rows := text.JoinRows(l.Rows(0, l.Height()))
		if err != nil || l.Text() != tc.want || rows != tc.want || selected != tc.want {
			t.Errorf("revision %d: text %q, rows %q, selected %q (%v), want %q", i, l.Text(), rows, selected, err, tc.want)
		}
	}
	if got := initial.Text(); got != "first\nalphabeta" {
		t.Errorf("retained text = %q", got)
	}
}

type clippedRows struct{ revisedRows }

func (clippedRows) HeightForWidth(int) int { return 1 }

func TestTranscriptProjectsOnlyTheRowsABlockDraws(t *testing.T) {
	rows := keepRows(persistent.Sequence[text.Row]{}, 0, text.Row{Content: text.Of("shown", grid.Style{})}, text.Row{Content: text.Of("cut", grid.Style{})})
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, clippedRows{revisedRows{narrow: rows}})
	transcriptCommit(t, transcriptScene(t, m), 8, 3, 1)
	if got := m.Layout().Text(); got != "shown" {
		t.Fatalf("one drawn row reads %q", got)
	}
}

func TestTranscriptReflowsARevisionThatSharesItsNewRows(t *testing.T) {
	row := func(content string) text.Row { return text.Row{Content: text.Of(content, grid.Style{})} }
	narrow := keepRows(persistent.Sequence[text.Row]{}, 0, row("one"), row("two"))
	wide := keepRows(persistent.Sequence[text.Row]{}, 0, row("one two"), row("three"))
	m := transcriptModel(t, base.TranscriptConfig{})
	item := transcriptAdd(t, m, revisedRows{narrow: narrow, wide: wide})
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 8, 3, 1)
	if err := m.Replace(item.ID(), revisedRows{narrow: narrow, wide: keepRows(wide, 2, row("four"))}); err != nil {
		t.Fatal(err)
	}
	transcriptCommit(t, root, 12, 3, 2)
	if got := m.Layout().Text(); got != "one two\nthree\nfour" {
		t.Fatalf("reflowed revision reads %q", got)
	}
}
