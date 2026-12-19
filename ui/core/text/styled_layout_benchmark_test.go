package text_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func BenchmarkStyledLayout(b *testing.B) {
	for _, count := range []int{1, 1024, 4096, 16384} {
		line := make(text.Line, count)
		tokens := [...]string{"key", ": ", "界", "  "}
		for i := range line {
			line[i] = text.Span{Text: tokens[i%len(tokens)]}
			if i%2 == 1 {
				line[i].Style.Attr = grid.Bold
			}
		}
		if count == 1 {
			line[0].Text = strings.Repeat("file 界面 e\u0301 ", 512)
		}
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			cfg := text.LayoutConfig{Lines: []text.Line{line}, Width: 32, Wrap: text.WrapWords, ReserveCaret: true}
			var layout *text.Layout
			b.ReportAllocs()
			for b.Loop() {
				layout = text.NewLayout(cfg)
			}
			if layout == nil || layout.Len() == 0 {
				b.Fatal("no rows")
			}
			last, ok := layout.RowRange(layout.Len() - 1)
			if !ok || last.End.Byte != line.ByteLen() {
				b.Fatal("lost bytes", last.End)
			}
		})
	}
}

func BenchmarkLayoutCopy(b *testing.B) {
	for _, count := range []int{1, 4096} {
		line := make(text.Line, count)
		for i := range line {
			line[i].Text = strings.Repeat("file 界面 e\u0301 ", 4096/count)
		}
		layout := text.NewLayout(text.LayoutConfig{Width: 45, Lines: []text.Line{line}, ReserveCaret: true})
		source := line.String()
		for _, n := range []int{12, len(source)} {
			b.Run(strconv.Itoa(count)+"spans/"+strconv.Itoa(n), func(b *testing.B) {
				selection := text.Range{
					Start: text.Position{Byte: (len(source) - n) / 2},
					End:   text.Position{Byte: (len(source) + n) / 2, Affinity: text.Backward},
				}
				want := source[layout.Normalize(selection.Start).Byte:layout.Normalize(selection.End).Byte]
				var got string
				b.ReportAllocs()
				for b.Loop() {
					got = layout.Text(selection)
				}
				if got != want || got == "" {
					b.Fatalf("copied %d bytes, want %d", len(got), len(want))
				}
			})
		}
	}
}
