package text_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func BenchmarkClippedBlockHeightOnResize(b *testing.B) {
	lines := make([]text.Line, 64)
	for i := range lines {
		lines[i] = text.Of(strings.Repeat("source ", 16), grid.Style{})
	}
	block := text.NewBlock(text.BlockConfig{Lines: lines})
	width := 60
	b.ReportAllocs()
	for b.Loop() {
		width = 121 - width
		if got := block.HeightForWidth(width); got != len(lines) {
			b.Fatalf("height = %d, want %d", got, len(lines))
		}
	}
}

func TestBlockOwnsSourceAndSharesLayoutWithProjection(t *testing.T) {
	lines := []text.Line{{{Text: "hello world"}}}
	block := text.NewBlock(text.BlockConfig{Lines: lines, Wrap: true})
	lines[0][0].Text = "changed"
	for _, width := range []int{0, 1, 5, 20} {
		rows := block.Rows(width)
		if block.HeightForWidth(width) != len(rows) {
			t.Fatal("height and rows disagree")
		}
		if width == 0 {
			continue
		}
		surface := grid.NewSurface(width, len(rows))
		block.Draw(surface.View())
		for y, row := range rows {
			for x, r := range row.Content.String() {
				cell, ok := surface.CellAt(x, y)
				if !ok || cell.Content() != string(r) {
					t.Fatalf("width=%d row=%d text=%q", width, y, row.Content.String())
				}
			}
		}
	}
	if got := block.Rows(20)[0].Content.String(); got != "hello world" {
		t.Fatal(got)
	}
	clipped := text.NewBlock(text.BlockConfig{Lines: []text.Line{{{Text: "abcdef"}}}})
	if rows := clipped.Rows(3); len(rows) != 1 || rows[0].Content.String() != "abc" {
		t.Fatal(rows)
	}
}

func TestBlockConcurrentWidthsAndReturnedRowMutation(t *testing.T) {
	t.Parallel()
	block := text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of("hello world", grid.Style{})}, Wrap: true})
	for _, width := range []int{5, 20, 7, 5} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			t.Parallel()
			for range 20 {
				rows := block.Rows(width)
				if len(rows) != block.HeightForWidth(width) {
					t.Fatal("inconsistent projection")
				}
				if len(rows) > 0 {
					rows[0].Content[0].Text = "mutated"
				}
				if block.Rows(width)[0].Content.String() == "mutated" {
					t.Fatal("cache exposed")
				}
				block.Draw(grid.NewSurface(width, 3).View())
			}
		})
	}
}

func TestClippedBlockMeasuresOneRowPerSourceLine(t *testing.T) {
	block := text.NewBlock(text.BlockConfig{Lines: []text.Line{nil, text.Of("宽字符", grid.Style{}), nil}})
	for _, width := range []int{-1, 0, 1, 8, 2} {
		want := 3
		if width <= 0 {
			want = 0
		}
		if got := block.HeightForWidth(width); got != want || got != len(block.Rows(width)) {
			t.Fatalf("width %d: height %d, want %d", width, got, want)
		}
	}
}
