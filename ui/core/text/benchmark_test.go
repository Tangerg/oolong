package text_test

import (
	"image"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

var benchmarkCoordinate int

var benchmarkPreview text.Line

func BenchmarkCommandLinePreview(b *testing.B) {
	chunk := strings.Repeat("x", 32)
	b.ReportAllocs()
	for b.Loop() {
		var decoder text.Decoder
		for range 256 {
			if _, err := decoder.Feed(chunk); err != nil {
				b.Fatal(err)
			}
			benchmarkPreview = decoder.Open()
		}
		lines, err := decoder.Flush()
		if err != nil || len(lines) != 1 {
			b.Fatalf("flush returned %d lines: %v", len(lines), err)
		}
		benchmarkPreview = lines[0]
	}
}

func BenchmarkWrappedLineQueries(b *testing.B) {
	line := text.Of(strings.Repeat("file 界面 e\u0301 ", 512), grid.Style{})
	prepared := text.NewLayout(text.LayoutConfig{Lines: []text.Line{line}, Width: 32, ReserveCaret: true})
	point := image.Pt(12, prepared.Len()-4)
	at := prepared.Hit(point)
	b.Run("Hit", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			prepared.Hit(point)
		}
	})
	b.Run("Caret", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			prepared.Caret(at)
		}
	})
	b.Run("WordAt", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			line.WordAt(6)
		}
	})
}

func BenchmarkExpandTabs(b *testing.B) {
	for _, sample := range []struct{ name, value string }{
		{"atom", "x"},
		{"label", strings.Repeat("abc中文", 1024)},
		{"tabs", strings.Repeat("a\tb\t", 1024)},
	} {
		b.Run(sample.name, func(b *testing.B) {
			source := text.Of(sample.value, grid.Style{Attr: grid.Bold})
			b.ReportAllocs()
			for b.Loop() {
				benchmarkPreview = source.ExpandTabs()
			}
			if benchmarkPreview.Width() != source.Width() || strings.Contains(benchmarkPreview.String(), "\t") {
				b.Fatal("expansion lost columns or left a tab")
			}
		})
	}
}

func BenchmarkWrap(b *testing.B) {
	// What a transcript pays every time it is laid out at a new width. Text without
	// spaces is one word wider than any row, which must cost no more to hold.
	for _, c := range []struct{ name, text string }{
		{"spaced", strings.Repeat("the quick brown fox jumps over the lazy dog ", 20)},
		{"unspaced", strings.Repeat("终端里的文字需要按宽度换行，每个字占两列。", 40)},
		{"trailing", "x" + strings.Repeat(" ", 32<<10)},
		{"separator", "hello" + strings.Repeat("\t", 4<<10) + "world"},
		{"indent", strings.Repeat(" ", 32<<10) + "x"},
	} {
		b.Run(c.name, func(b *testing.B) {
			line := text.Of(c.text, grid.Style{})
			b.ReportAllocs()
			var rows []text.Wrapped
			for b.Loop() {
				rows = line.Wrap(80)
			}
			if len(rows) == 0 || rows[0].Line.Width() == 0 {
				b.Fatal("missing first row")
			}
		})
	}
}

func BenchmarkWidth(b *testing.B) {
	// The one width authority, which everything that measures or draws goes
	// through.
	const s = "the quick brown fox 中文 with a combining é and an emoji 🙂"

	b.ReportAllocs()
	for b.Loop() {
		_ = text.Width(s)
	}
}

func BenchmarkColumnOf(b *testing.B) {
	for _, tc := range []struct {
		name   string
		text   string
		offset int
	}{
		{"plain/end", strings.Repeat("the quick brown fox ", 8), -1},
		{"plain/early-in-long", strings.Repeat("a", 10_000), 10},
		{"unicode/end", strings.Repeat("the quick 中文 fox ", 8), -1},
		{"unicode/early-in-long", strings.Repeat("中", 10_000), len("中")},
		{"unicode/after-early-offset", strings.Repeat("a", 10_000) + "中", 10},
	} {
		offset := tc.offset
		if offset < 0 {
			offset = len(tc.text)
		}
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchmarkCoordinate = text.ColumnOf(tc.text, offset)
			}
		})
		b.Run(tc.name+"/styled", func(b *testing.B) {
			line := text.Line{{Text: tc.text[:offset]}, {Text: tc.text[offset:], Style: grid.Style{Attr: grid.Bold}}}
			b.ReportAllocs()
			for b.Loop() {
				benchmarkCoordinate = line.ColumnOf(offset)
			}
		})
	}
}

func BenchmarkOffsetAt(b *testing.B) {
	for _, tc := range []struct {
		name   string
		text   string
		column int
	}{
		{"plain/end", strings.Repeat("the quick brown fox ", 8), -1},
		{"plain/early-in-long", strings.Repeat("a", 10_000), 10},
		{"unicode/end", strings.Repeat("the quick 中文 fox ", 8), -1},
		{"unicode/early-in-long", strings.Repeat("中", 10_000), 2},
		{"unicode/after-early-column", strings.Repeat("a", 10_000) + "中", 10},
	} {
		b.Run(tc.name, func(b *testing.B) {
			column := tc.column
			if column < 0 {
				column = len(tc.text)
			}
			b.ReportAllocs()
			for b.Loop() {
				benchmarkCoordinate = text.OffsetAt(tc.text, column)
			}
		})
	}
}

func BenchmarkTruncate(b *testing.B) {
	const s = "the quick brown fox jumps over the lazy dog and keeps going for a while"

	b.ReportAllocs()
	for b.Loop() {
		_ = text.Of(s, grid.Style{}).Truncate(40, "…").String()
	}
}
