package base

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func BenchmarkSearchDenseMatches(b *testing.B) {
	for _, rows := range []int{100, 10_000} {
		b.Run(fmt.Sprintf("rows=%d", rows), func(b *testing.B) {
			corpus := make([]text.Row, rows)
			for i := range corpus {
				corpus[i].Content = text.Line{{Text: strings.Repeat("cat ", 9) + "cat"}}
			}
			config := ScanConfig{Query: "cat", Rows: corpus, MaxMatches: rows * 10}
			b.ReportAllocs()
			for b.Loop() {
				got, err := Scan(b.Context(), config)
				if err != nil || len(got.Matches) != config.MaxMatches {
					b.Fatal(err, len(got.Matches))
				}
			}
		})
	}
}

// A near miss at every starting position exposes a repeated prefix scan.
func BenchmarkSearchRepeatedPrefix(b *testing.B) {
	for _, n := range []int{2, 512} {
		b.Run(fmt.Sprintf("query=%d", n), func(b *testing.B) {
			const size = 32 << 10
			cfg := ScanConfig{Query: strings.Repeat("a", n-1) + "b", Rows: []text.Row{{Content: text.Line{{Text: strings.Repeat("a", size)}}}}}
			b.SetBytes(size)
			b.ReportAllocs()
			for b.Loop() {
				got, err := Scan(b.Context(), cfg)
				if err != nil || len(got.Matches) != 0 {
					b.Fatal(err, len(got.Matches))
				}
			}
		})
	}
}

func BenchmarkSearchNoMatch(b *testing.B) {
	corpus := []text.Row{{Content: text.Line{{Text: strings.Repeat("nothing here ", 10_000)}}}}
	config := ScanConfig{Query: "absent", Rows: corpus}
	b.ReportAllocs()
	for b.Loop() {
		got, err := Scan(b.Context(), config)
		if err != nil || len(got.Matches) != 0 {
			b.Fatal(err, len(got.Matches))
		}
	}
}

func BenchmarkScanLongUnicodeRow(b *testing.B) {
	config := ScanConfig{Query: "猫", Rows: []text.Row{{Content: text.Line{{Text: strings.Repeat("猫犬", 2000)}}}}}
	for b.Loop() {
		result, err := Scan(b.Context(), config)
		if err != nil || len(result.Matches) != 2000 {
			b.Fatal(err, len(result.Matches))
		}
	}
}

func BenchmarkScanLongStyledRow(b *testing.B) {
	const matches = 2000
	line := make(text.Line, matches)
	for i := range line {
		line[i] = text.Span{Text: "猫犬"}
		if i%2 != 0 {
			line[i].Style.Attr = grid.Bold
		}
	}
	config := ScanConfig{Query: "猫", Rows: []text.Row{{Content: line}}}
	b.ReportAllocs()
	for b.Loop() {
		result, err := Scan(b.Context(), config)
		if err != nil || len(result.Matches) != matches {
			b.Fatal(err, len(result.Matches))
		}
	}
}
