package text_test

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestLayoutUsesOneMappingForWrappingCaretHitAndSelection(t *testing.T) {
	l := text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of("a界bcd", grid.Style{}), text.Of("x\ty", grid.Style{})}, Width: 4, Revision: 7})
	rows := l.Rows()
	if len(rows) != 5 || rows[0].Content.String() != "a界b" || rows[1].Content.String() != "cd" {
		t.Fatalf("rows: %+v", rows)
	}
	boundary := len("a界b")
	if point := l.Caret(text.Position{Byte: boundary}); point != image.Pt(0, 1) {
		t.Fatalf("forward affinity: %v", point)
	}
	if point := l.Caret(text.Position{Byte: boundary, Affinity: text.Backward}); point != image.Pt(4, 0) {
		t.Fatalf("backward affinity: %v", point)
	}
	if hit := l.Hit(image.Pt(2, 0)); hit.Byte != 1 {
		t.Fatalf("wide cluster was split: %+v", hit)
	}
	if hit := l.Hit(image.Pt(4, 0)); hit.Byte != boundary || hit.Affinity != text.Backward {
		t.Fatalf("row-end affinity: %+v", hit)
	}
	selected := text.Range{Start: text.Position{Byte: 1}, End: text.Position{Byte: boundary}}
	if rects := l.Rects(selected); !slices.Equal(rects, []image.Rectangle{image.Rect(1, 0, 4, 1)}) {
		t.Fatalf("selection cells: %v", rects)
	}
	if value := l.Text(selected); value != "界b" {
		t.Fatalf("selected logical text: %q", value)
	}
	if l.Revision() != 7 {
		t.Fatal("layout lost its source revision")
	}
}

func TestRowRangeReportsTheLogicalIntervalAtEachSoftBreak(t *testing.T) {
	l := text.NewLayout(text.LayoutConfig{
		Lines: []text.Line{text.Of("字ab", grid.Style{}), nil},
		Width: 3, Wrap: text.WrapGraphemes,
	})
	want := []text.Range{
		{End: text.Position{Byte: 4, Affinity: text.Backward}},
		{Start: text.Position{Byte: 4}, End: text.Position{Byte: 5, Affinity: text.Backward}},
		{Start: text.Position{Line: 1}, End: text.Position{Line: 1, Affinity: text.Backward}},
	}
	for i, interval := range want {
		got, ok := l.RowRange(i)
		if !ok || got != interval || l.Caret(got.Start).Y != i || l.Caret(got.End).Y != i {
			t.Errorf("row %d has interval %+v, %t; want %+v on that row", i, got, ok, interval)
		}
	}
	for _, i := range []int{-1, l.Len()} {
		if _, ok := l.RowRange(i); ok {
			t.Errorf("row %d exists in layout of length %d", i, l.Len())
		}
	}
}

func TestCaretInsideAWrappedGraphemeResolvesAtItsLogicalBoundary(t *testing.T) {
	// The flag crosses a style boundary and fills the entire second row.
	line := text.Line{{Text: "ab🇯"}, {Text: "🇵", Style: grid.Style{Attr: grid.Bold}}}
	for _, reserve := range []bool{false, true} {
		l := text.NewLayout(text.LayoutConfig{Lines: []text.Line{nil, line, nil}, Width: 2, ReserveCaret: reserve})
		start, end := text.Position{Line: 1, Byte: 2, Affinity: text.Backward}, text.Position{Line: 1, Byte: line.ByteLen()}
		back, forward := image.Pt(2, 1), image.Pt(2, 2)
		if reserve {
			back, forward = image.Pt(0, 2), image.Pt(0, 3)
		}
		for at := start.Byte + 1; at < end.Byte; at++ {
			for _, want := range []struct {
				position text.Position
				point    image.Point
			}{{start, back}, {end, forward}} {
				p := text.Position{Line: 1, Byte: at, Affinity: want.position.Affinity}
				if l.Normalize(p) != want.position || l.Caret(p) != want.point {
					t.Fatalf("reserve=%v position=%+v: normalized=%+v caret=%v", reserve, p, l.Normalize(p), l.Caret(p))
				}
			}
		}
	}
}

func TestLayoutNormalizesClustersAndPreservesHardNewlines(t *testing.T) {
	l := text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of("e\u0301👨‍👩‍👧‍👦", grid.Style{}), text.Of("tail", grid.Style{})}, Width: 2})
	if position := l.Normalize(text.Position{Byte: 1, Affinity: text.Backward}); position.Byte != 0 {
		t.Fatalf("backward normalization: %+v", position)
	}
	if position := l.Normalize(text.Position{Byte: 1}); position.Byte != len("e\u0301") {
		t.Fatalf("forward normalization: %+v", position)
	}
	end := text.Position{Line: 2}
	if copied := l.Text(text.Range{End: end}); copied != "e\u0301👨‍👩‍👧‍👦\ntail" {
		t.Fatalf("soft/hard line breaks: %q", copied)
	}
	other := text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of("e\u0301👨‍👩‍👧‍👦", grid.Style{}), text.Of("tail", grid.Style{})}, Width: 20})
	anchor := l.Hit(image.Pt(0, 1))
	if got := other.Hit(other.Caret(anchor)); got.Line != anchor.Line || got.Byte != anchor.Byte {
		t.Fatalf("resize changed logical anchor: %+v -> %+v", anchor, got)
	}
}

func TestLayoutOwnsSourceAndNeverCopiesHiddenControlBytes(t *testing.T) {
	lines := []text.Line{text.Of("a\x1bb\x00c\t", grid.Style{})}
	l := text.NewLayout(text.LayoutConfig{Lines: lines, Width: 0})
	lines[0][0].Text = "changed"
	rows := l.Rows()
	rows[0].Content[0].Text = "another change"
	if value := l.Text(text.Range{End: text.Position{Line: 1}}); value != "abc\t" {
		t.Fatalf("unsafe or aliased logical text: %q", value)
	}
	row, ok := l.Row(0)
	if !ok || row.Width() != row.Content.Width() {
		t.Fatal("row metrics differ from terminal metrics")
	}
	surface := grid.NewSurface(12, 1)
	l.Draw(surface.View(), grid.Style{})
	if cell, ok := surface.CellAt(2, 0); !ok || cell.Content() != "c" {
		t.Fatalf("draw: %+v", cell)
	}
}

func TestLayoutPreservesWhitespaceAndClipsSelectionWithoutSplittingAtoms(t *testing.T) {
	l := text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of("word   next", grid.Style{})}, Width: 5})
	var joined strings.Builder
	for _, row := range l.Rows() {
		joined.WriteString(row.Content.String())
	}
	if joined.String() != "word   next" {
		t.Fatalf("editable wrapping consumed characters: %q", joined.String())
	}
	unwrapped := text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of("abcdef", grid.Style{})}, Width: 2, Wrap: text.WrapNone})
	if unwrapped.Len() != 1 {
		t.Fatal("no-wrap mode wrapped")
	}
	if rects := unwrapped.Rects(text.Range{End: text.Position{Byte: 6}}); !slices.Equal(rects, []image.Rectangle{image.Rect(0, 0, 2, 1)}) {
		t.Fatalf("selection escaped allocation: %v", rects)
	}
}

func TestReservedInsertionCaretSharesLayoutHitAndSelection(t *testing.T) {
	for _, value := range []string{"abcd", "abcdefgh", "界界", "a\u0301bcd"} {
		t.Run(value, func(t *testing.T) {
			passive := text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of(value, grid.Style{})}, Width: 4})
			editable := text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of(value, grid.Style{})}, Width: 4, ReserveCaret: true})
			if editable.Len() != passive.Len()+1 {
				t.Fatalf("full final row lacks its insertion row: %v", editable.Rows())
			}
			for _, affinity := range []text.Affinity{text.Forward, text.Backward} {
				end := text.Position{Byte: len(value), Affinity: affinity}
				point := editable.Caret(end)
				if point != image.Pt(0, editable.Len()-1) {
					t.Fatalf("end caret = %v", point)
				}
				if hit := editable.Hit(point); hit.Line != end.Line || hit.Byte != end.Byte {
					t.Fatalf("insertion row hit = %+v", hit)
				}
			}
			selection := text.Range{End: text.Position{Byte: len(value)}}
			if !slices.Equal(editable.Rects(selection), passive.Rects(selection)) || editable.Text(selection) != value {
				t.Fatal("caret reservation altered document selection")
			}
		})
	}
	for _, cfg := range []text.LayoutConfig{
		{Lines: []text.Line{text.Of("abc", grid.Style{})}, Width: 4, ReserveCaret: true},
		{Lines: []text.Line{text.Of("abcd", grid.Style{})}, Width: 4, Wrap: text.WrapNone, ReserveCaret: true},
		{Lines: []text.Line{text.Of("abcd", grid.Style{})}, ReserveCaret: true},
	} {
		if got := text.NewLayout(cfg).Len(); got != 1 {
			t.Fatalf("unneeded insertion row for %+v: %d rows", cfg, got)
		}
	}
}

func FuzzLayoutPositionsRemainGraphemeBoundaries(f *testing.F) {
	for _, value := range []string{"hello world", "你\t好 e\u0301", "👨‍👩‍👧‍👦x", "a  b", "\xffa\x1b"} {
		f.Add(value, uint8(4))
	}
	f.Fuzz(func(t *testing.T, source string, width uint8) {
		if len(source) > 1024 {
			return
		}
		logical := text.Of(source, grid.Style{}).Display().String()
		l := text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of(source, grid.Style{})}, Width: int(width%32) + 1})
		boundaries := map[int]bool{0: true, len(logical): true}
		for at, cluster := range text.Clusters(logical) {
			boundaries[at], boundaries[at+len(cluster)] = true, true
		}
		var joined strings.Builder
		for y, row := range l.Rows() {
			if !boundaries[row.From] || !boundaries[row.To] {
				t.Fatalf("wrap split a grapheme: %+v", row)
			}
			joined.WriteString(row.Content.String())
			for x := 0; x <= min(row.Width()+1, 128); x++ {
				position := l.Hit(image.Pt(x, y))
				if !boundaries[position.Byte] {
					t.Fatalf("hit split a grapheme: %+v", position)
				}
				if normalized := l.Normalize(position); normalized != position {
					t.Fatalf("hit was not normalized: %+v -> %+v", position, normalized)
				}
			}
		}
		if joined.String() != logical {
			t.Fatalf("wrap changed logical text: %q -> %q", logical, joined.String())
		}
	})
}
