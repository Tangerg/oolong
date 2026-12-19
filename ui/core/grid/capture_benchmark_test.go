package grid_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
)

func BenchmarkCapture(b *testing.B) {
	for _, tc := range []struct {
		name        string
		rows, width int
		line        string
	}{
		{"single", 1, 80, "ready"},
		{"chat", 24, 100, "here is one line of output."},
		{"sparse", 180, 61, "• item"},
		{"dense", 180, 61, strings.Repeat("x", 61)},
		{"wide", 180, 120, strings.Repeat("汉字", 30)},
		{"tall", 2048, 100, "a transcript"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			cfg := grid.CaptureConfig{Width: tc.width, Content: content(tc.rows, func(v grid.View) {
				clip := v.Visible()
				for y := clip.Min.Y; y < clip.Max.Y; y++ {
					v.Text(0, y, tc.line, grid.Style{})
				}
			})}
			b.ReportAllocs()
			var f grid.Frozen
			for b.Loop() {
				var err error
				f, err = grid.Capture(cfg)
				if err != nil {
					b.Fatal(err)
				}
			}
			rows, err := f.Rows(tc.width)
			if err != nil || len(rows) != tc.rows {
				b.Fatalf("rows=%d, err=%v", len(rows), err)
			}
			for i, row := range rows {
				var out strings.Builder
				for _, cell := range row {
					out.WriteString(cell.Content())
				}
				if out.String() != tc.line {
					b.Fatalf("row %d = %q", i, out.String())
				}
			}
		})
	}
}
