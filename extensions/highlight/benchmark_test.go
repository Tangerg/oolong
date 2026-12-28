package highlight_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/ui/core/text"
)

func BenchmarkSourceLines(b *testing.B) {
	renderer, err := highlight.New("github-dark")
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name, language, line string
		rows                 int
	}{
		{"short", "go", "const hello = \"你好\" // greeting\n", 3},
		{"code", "go", "func abs(x int) int { if x < 0 { return -x }; return x } // sign\n", 512},
		{"plain", "text", "streaming text // 你好 🙂\n", 4096},
		{"block", "go", "/* multi-line comment\nsecond line\nthird line */\n", 1024},
		{"json", "json", "{\"first\":1,\"second\":\"ok\",\"third\":false}\n", 512},
	} {
		b.Run(tc.name, func(b *testing.B) {
			source := strings.Repeat(tc.line, tc.rows)
			var lines []text.Line
			b.ReportAllocs()
			b.SetBytes(int64(len(source)))
			for b.Loop() {
				lines = renderer.Lines(tc.language, source)
			}
			want := strings.Split(source, "\n")
			if len(want) != len(lines) {
				b.Fatalf("Lines(%s) gave %d rows, want %d", tc.language, len(lines), len(want))
			}
			for i, line := range lines {
				if line.String() != want[i] {
					b.Fatalf("line %d differs", i)
				}
			}
		})
	}
}
