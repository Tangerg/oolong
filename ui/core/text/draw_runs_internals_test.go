package text

import (
	"strings"
	"testing"
	"unicode"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/internal/grapheme"
	"github.com/Tangerg/oolong/ui/core/layout"
)

// A separable section is drawn without segmenting it, which is sound only while
// every standalone rune is kept by display and takes columns, as printable ASCII
// does: a zero-width or dropped one would need the line's own placement.
func TestStandaloneRunesAreDrawnAsTheyAre(t *testing.T) {
	for r := rune(0x80); r <= unicode.MaxRune; r++ {
		if !grapheme.Standalone(r) {
			continue
		}
		if droppedRune(r) || grid.ClusterWidth(string(r)) == 0 {
			t.Fatalf("standalone %U is dropped or takes no column", r)
		}
		if !separable(Line{{Text: string(r)}}) {
			t.Fatalf("%U is standalone but its section is not separable", r)
		}
	}
	for _, text := range []string{"a\u0301", "中\u0301", "\r\n", "👩", "\x1b", "\xff", "ｶﾞ"} {
		if separable(Line{{Text: text}}) {
			t.Fatalf("%q is separable, but the line must segment it", text)
		}
	}
}

// drawByCluster is how Line.Draw worked before it drew runs: one View.Text call
// per unit. It is the reference the run drawing must reproduce cell for cell.
func drawByCluster(l Line, v grid.View, x, y int) int {
	col, linkStart := 0, 0
	var target string
	endLink := func() {
		if target != "" {
			v.Link(layout.Translate(x, linkStart), y, col-linkStart, target)
		}
	}
	for u := range l.eachUnit() {
		if link := u.link(); link != target {
			endLink()
			linkStart, target = col, link
		}
		if u.linked && u.width > 0 {
			v.Text(layout.Translate(x, col), y, u.cluster, u.style())
		}
		col = layout.Sum(col, u.width)
	}
	endLink()
	return col
}

// fuzzLine turns bytes into spans. A byte below 8 ends the current span and
// chooses how the next one differs: style, link, or a BreakBefore boundary.
func fuzzLine(data string) Line {
	var line Line
	span := Span{}
	var text strings.Builder
	flush := func() {
		span.Text = text.String()
		line = append(line, span)
		text.Reset()
	}
	for i := range len(data) {
		b := data[i]
		if b >= 8 {
			text.WriteByte(b)
			continue
		}
		flush()
		span = Span{Style: grid.Style{FG: grid.PaletteColor(b)}}
		switch b % 4 {
		case 1:
			span.Link = "https://example.test/" + string(rune('a'+b))
		case 2:
			span.BreakBefore = true
		case 3:
			span.Link, span.BreakBefore = "https://example.test/x", true
		}
	}
	flush()
	return line
}

func FuzzLineDrawRunsMatchClusterDrawing(f *testing.F) {
	for _, seed := range []string{
		"plain ASCII text",
		"a\x01b\x02c\x03d",
		"tab\there\x01linked\ttab",
		"é combining\x02́ standalone mark",
		"👩\x01\u200d💻 split emoji",
		"🇨🇳\x02🇬🇧🇺 flags",
		"中文\x01宽字符\x03ｶﾞ",
		"ctrl\x1b[31m\x7fdel\u0085c1",
		"\xff\xfe malformed \xe2\x82",
		"क्\x01क conjunct",
		"zero\u200bwidth\x01\u200b",
		"plain\x05linked\x04plain\x05again",
		"中文：“引号”\x01《书名》\t——…\x02宽\x03字\t",
		"code\tcolumn\x01\tlinked tab\x05中\x04文",
	} {
		f.Add(seed, 4, 24) // drawn from the view's left edge
		f.Add(seed, 1, 9)  // starting left of the view and cut on its right
	}
	f.Fuzz(func(t *testing.T, data string, x, width int) {
		if len(data) > 256 {
			data = data[:256]
		}
		x, width = x%20-4, width%30
		line := fuzzLine(data)
		draw := func(paint func(Line, grid.View, int, int) int) (*grid.Surface, int) {
			s := grid.NewSurface(24, 1)
			v := s.View().Sub(grid.Area(2, 0, width, 1))
			return s, paint(line, v, x, 0)
		}
		got, gotCol := draw(Line.Draw)
		want, wantCol := draw(drawByCluster)
		if gotCol != wantCol {
			t.Fatalf("%q: Draw advanced %d, want %d", data, gotCol, wantCol)
		}
		gotRow, wantRow := got.Row(0), want.Row(0)
		for i := range wantRow {
			if gotRow[i] != wantRow[i] {
				t.Fatalf("%q at x=%d width=%d: column %d is %+v, want %+v", data, x, width, i, gotRow[i], wantRow[i])
			}
		}
	})
}
