package text_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func BenchmarkLineDraw(b *testing.B) {
	for name, line := range map[string]text.Line{
		"ASCII":      text.Of(strings.Repeat("a", 120), grid.Style{}),
		"CJK":        text.Of(strings.Repeat("中文", 30), grid.Style{}),
		"CJKProse":   text.Of(strings.Repeat("他说：“请看《指南》——好🙂。”", 3), grid.Style{}),
		"SplitEmoji": {{Text: "👩"}, {Text: "\u200d💻"}},
	} {
		b.Run(name, func(b *testing.B) {
			v := grid.NewSurface(120, 40).View()
			b.ReportAllocs()
			for b.Loop() {
				for y := range 40 {
					line.Draw(v, 0, y)
				}
			}
		})
	}
}

func BenchmarkBlockStableDraw(b *testing.B) {
	for _, n := range []int{1000, 10000} {
		b.Run(strings.Repeat("x", n/1000), func(b *testing.B) {
			lines := make([]text.Line, n)
			for i := range lines {
				lines[i] = text.Of("a stable code line", grid.Style{})
			}
			block := text.NewBlock(text.BlockConfig{Lines: lines, Wrap: true})
			v := grid.NewSurface(80, 3).View()
			block.Draw(v)
			b.ReportAllocs()
			for b.Loop() {
				block.Draw(v)
			}
		})
	}
}

func BenchmarkLinkedLineDraw(b *testing.B) {
	v := grid.NewSurface(512, 1).View()
	line := text.Line{{Text: strings.Repeat("x", 512), Link: strings.Repeat("target", 2048)}}
	b.ReportAllocs()
	for b.Loop() {
		line.Draw(v, 0, 0)
	}
}

func BenchmarkTruncateLongLabel(b *testing.B) {
	line := text.Of(strings.Repeat("a", 1<<18), grid.Style{})
	b.ReportAllocs()
	for b.Loop() {
		_ = line.Truncate(16, "…")
	}
}
