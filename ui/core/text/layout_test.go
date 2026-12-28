package text_test

import (
	"image"
	"math/rand/v2"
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
	// The flag is split between two spans and fills the second row.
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

func TestLayoutInheritsStylePerDrawWithoutChangingPreparedRows(t *testing.T) {
	ink := grid.PaletteColor(2)
	const target = "https://example.test"
	var lines []text.Line
	for _, value := range []string{"界", "👩‍💻"} {
		lines = append(lines, text.Line{{Text: value, Style: grid.Style{FG: ink, Attr: grid.Bold}, Link: target}})
	}
	l := text.NewLayout(text.LayoutConfig{Lines: lines, Width: 4})
	for _, base := range []grid.Style{{FG: grid.PaletteColor(3), BG: grid.PaletteColor(4), Attr: grid.Italic}, {}} {
		surface := grid.NewSurface(4, len(lines))
		l.Draw(surface.View(), base)
		want := grid.Style{FG: ink, BG: base.BG, Attr: grid.Bold | base.Attr}
		for y, line := range lines {
			cell, ok := surface.CellAt(0, y)
			if !ok || cell.Content() != line.String() || cell.Style != want || cell.Link != target {
				t.Fatalf("row %d with base %+v: got %+v, want style %+v and link %q", y, base, cell, want, target)
			}
		}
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
			for y := range editable.Len() {
				hit := editable.Hit(image.Pt(8, y))
				if point := editable.Caret(hit); point.Y != y || point.X >= editable.Width() {
					t.Fatalf("hit beyond row %d placed the caret at %v", y, point)
				}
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

func TestLayoutClipsIndependentBoundariesAtSoftBreaks(t *testing.T) {
	const link = "https://example.com"
	line := text.Line{{Text: "a"}, {BreakBefore: true}, {}, {Text: "bc", Link: link, BreakBefore: true}}
	layout := text.NewLayout(text.LayoutConfig{Lines: []text.Line{line}, Width: 1, Wrap: text.WrapGraphemes})
	want := text.Line{{BreakBefore: true}, {Text: "b", Link: link, BreakBefore: true}}
	clipped := line.Slice(1, 2)
	if !slices.Equal(clipped, want) || line.Slice(2, 2) != nil {
		t.Fatalf("Slice(1, 2) = %+v, want %+v; Slice(2, 2) = %+v, want nil", clipped, want, line.Slice(2, 2))
	}
	clipped[1].Text = "mutated"
	if line.String() != "abc" {
		t.Fatal("slice mutated the source")
	}
	rows := layout.Rows()
	if len(rows) != 3 || !slices.Equal(rows[1].Content, want) ||
		!slices.Equal(rows[2].Content, text.Line{{Text: "c", Link: link}}) {
		t.Fatalf("independent boundary or link lost: %+v", rows)
	}
	rows[0].Content[0].Text = "mutated"
	if got := layout.Text(text.Range{End: text.Position{Byte: 3}}); got != "abc" {
		t.Fatalf("row mutated the layout: %q", got)
	}
}

func TestReplaceLinesKeepsDetachedRowsAndOwnsTheReplacement(t *testing.T) {
	layout := text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of("before", grid.Style{}), text.Of("tail", grid.Style{})}})
	old, _ := layout.Row(0)
	rows := layout.Rows()
	lines := []text.Line{text.Of("after", grid.Style{}), nil}
	layout.ReplaceLines(0, 1, lines, 2)
	lines[0][0].Text = "mutated"
	if old.Content.String() != "before" || rows[1].Line != 1 || rows[1].Content.String() != "tail" {
		t.Fatalf("replacement changed prior snapshots: %+v, %+v", old, rows)
	}
	rows[1].Content[0].Text = "changed"
	if got := layout.Text(text.Range{End: text.Position{Line: 3}}); got != "after\n\ntail" {
		t.Fatalf("layout aliases input or old rows: %q", got)
	}
}

func TestReplaceLinesMatchesAFreshLayout(t *testing.T) {
	pieces := []string{"a", "word ", " ", "界", "é", "\t", "\x1b", "👩‍💻", "long-unbroken-token"}
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // reproducibility is the point
	document := func(n int) []text.Line {
		lines := make([]text.Line, n)
		for i := range lines {
			var b strings.Builder
			for range random.IntN(6) {
				b.WriteString(pieces[random.IntN(len(pieces))])
			}
			lines[i] = text.Of(b.String(), grid.Style{})
		}
		return lines
	}
	for _, wrap := range []text.WrapMode{text.WrapWords, text.WrapGraphemes, text.WrapNone} {
		for _, width := range []int{0, 1, 3, 8} {
			for _, reserve := range []bool{false, true} {
				config := text.LayoutConfig{Lines: document(1 + random.IntN(6)), Width: width, Wrap: wrap, ReserveCaret: reserve}
				layout := text.NewLayout(config)
				for revision := range uint64(20) {
					first := random.IntN(len(config.Lines) + 1)
					count := random.IntN(len(config.Lines) - first + 1)
					replacement := document(random.IntN(3))
					config.Lines = slices.Concat(config.Lines[:first], replacement, config.Lines[first+count:])
					layout.ReplaceLines(first, count, replacement, revision)
					fresh := text.NewLayout(config)
					if got, want := layout.Rows(), fresh.Rows(); !slices.EqualFunc(got, want, sameRow) {
						t.Fatalf("wrap %d width %d reserve %t: updated rows %+v, want %+v", wrap, width, reserve, got, want)
					}
					if layout.Revision() != revision || layout.Width() != fresh.Width() {
						t.Fatalf("after replacement: revision %d width %d", layout.Revision(), layout.Width())
					}
				}
			}
		}
	}
}

func sameRow(a, b text.LayoutRow) bool {
	return a.Line == b.Line && a.From == b.From && a.To == b.To && a.Joined == b.Joined && slices.Equal(a.Content, b.Content)
}

func TestReplaceLinesOutsideTheLayoutPanics(t *testing.T) {
	layout := text.NewLayout(text.LayoutConfig{Lines: []text.Line{text.Of("one", grid.Style{})}})
	for _, edit := range [][2]int{{-1, 0}, {0, 2}, {2, 0}, {0, -1}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("ReplaceLines(%d, %d) did not panic", edit[0], edit[1])
				}
			}()
			layout.ReplaceLines(edit[0], edit[1], nil, 0)
		}()
	}
}

func TestTextRectsClipRowsAndLeaveNewlineMarkersToRects(t *testing.T) {
	l := text.NewLayout(text.LayoutConfig{
		Lines: []text.Line{text.Of("ab界x", grid.Style{}), nil, text.Of("t\t", grid.Style{}), text.Of("end", grid.Style{})},
		Width: 4, Wrap: text.WrapGraphemes, ReserveCaret: true,
	})
	selection := text.Range{Start: text.Position{Line: 3, Byte: 1}, End: text.Position{Byte: 2}}
	want := []image.Rectangle{image.Rect(2, 0, 4, 1), image.Rect(0, 1, 1, 2), image.Rect(0, 3, 1, 4), image.Rect(0, 4, text.TabStop, 5), image.Rect(0, 6, 1, 7)}
	if got := slices.Collect(l.TextRects(selection, 1, 6)); !slices.Equal(got, want[1:4]) {
		t.Fatalf("clipped selection = %v, want %v", got, want[1:4])
	}
	rects := l.TextRects(selection, -1, l.Len()+1)
	for rect := range rects {
		if rect != want[0] {
			t.Fatalf("first rectangle = %v", rect)
		}
		break
	}
	if got := slices.Collect(rects); !slices.Equal(got, want) {
		t.Fatalf("repeated selection = %v, want %v", got, want)
	}
	withBreaks := []image.Rectangle{want[0], image.Rect(0, 1, 2, 2), image.Rect(0, 2, 1, 3), want[2], image.Rect(0, 4, 4, 5), image.Rect(0, 5, 1, 6), want[4]}
	if got := l.Rects(selection); !slices.Equal(got, withBreaks) {
		t.Fatalf("marked selection = %v, want %v", got, withBreaks)
	}
}

func TestEmptyLayoutQueriesHaveNoPositionOrText(t *testing.T) {
	p := text.Position{Line: 1, Byte: 5}
	for _, l := range []*text.Layout{nil, {}, text.NewLayout(text.LayoutConfig{})} {
		span := text.Range{End: p}
		if l.Normalize(p) != (text.Position{}) || l.Caret(p) != (image.Point{}) || l.Hit(image.Pt(1, 1)) != (text.Position{}) || l.Text(span) != "" || len(l.Rects(span)) != 0 {
			t.Fatal("empty layout produced content")
		}
		for rect := range l.TextRects(span, 0, 1) {
			t.Fatalf("empty layout drew %v", rect)
		}
	}
}

func TestRangeCopiesExactBytesOrRejectsBeforeWriting(t *testing.T) {
	lines := []text.Line{{{Text: "界a"}}, nil, {{Text: "b"}, {Text: "c"}}}
	var out strings.Builder
	out.WriteString("prefix")
	span := text.Range{Start: text.Position{Byte: 1}, End: text.Position{Line: 2, Byte: 1}}
	span.AppendText(&out, lines)
	want := "prefix" + "界a"[1:] + "\n\nb"
	if got := out.String(); got != want {
		t.Fatalf("copied %q want %q", got, want)
	}
	for _, bad := range []text.Range{
		{Start: span.End, End: span.Start},
		{Start: text.Position{Byte: 2}, End: text.Position{Byte: 1}},
		{Start: text.Position{Line: -1}},
		{Start: text.Position{Byte: -1}},
		{Start: text.Position{Byte: 5}, End: span.End},
		{End: text.Position{Line: 2, Byte: 3}},
		{End: text.Position{Line: 3}},
	} {
		func() {
			defer func() {
				if recover() == nil || out.String() != want {
					t.Errorf("invalid range %+v left %q", bad, out.String())
				}
			}()
			bad.AppendText(&out, lines)
		}()
	}
}
