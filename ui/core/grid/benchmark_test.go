package grid_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	coretext "github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func BenchmarkInlineScrollbackFrame(b *testing.B) {
	const width, rows = 80, 1024
	for _, tc := range []struct{ name, line string }{
		{"ASCII", strings.Repeat("one line of output. ", 4)},
		{"CJK", strings.Repeat("终端输出", 10)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			frozen, err := grid.Capture(grid.CaptureConfig{Width: width, Content: content(rows, func(v grid.View) {
				visible := v.Visible()
				for y := visible.Min.Y; y < visible.Max.Y; y++ {
					v.Text(0, y, tc.line, grid.Style{})
				}
			})})
			testcheck.NoError(b, err)
			canvas := grid.NewInline(width, 24)
			prepare := func() []byte {
				canvas.Frame()
				frame, err := canvas.Prepare(frozen)
				testcheck.NoError(b, err)
				payload := frame.TakeBytes()
				frame.Commit()
				return payload
			}
			if got := bytes.Count(prepare(), []byte(tc.line)); got != rows {
				b.Fatalf("encoded %d complete rows, want %d", got, rows)
			}
			b.ReportAllocs()
			for b.Loop() {
				if len(prepare()) < len(tc.line)*rows {
					b.Fatal("short scrollback frame")
				}
			}
		})
	}
}

// The positioning claims three things about what a frame costs, and none of them
// was measured. These measure them.
//
// What is being compared is not another library — that would need one — but this
// library against itself: a frame that changed nothing against one that changed a
// row, and a cell diff against the full repaint it replaces. Those are the numbers
// the design rests on.

func paragraph(s *grid.Screen) grid.View {
	v := s.Frame()
	w, h := s.Size()
	line := strings.Repeat("the quick brown fox jumps over the lazy dog ", 4)
	for y := range h {
		v.Text(0, y, line[y%20:y%20+min(w, 60)], grid.Style{
			FG: grid.RGBColor(uint8(y*7), 0x80, 0xC0),
		})
	}
	return v
}

func BenchmarkFrameThatChangedNothing(b *testing.B) {
	// The claim: an idle interface is silent on the wire. What this measures is
	// what silence costs, which is the diff of a screen against itself.
	s := grid.NewScreen(120, 40)
	paragraph(s)
	testcheck.NoError(b, s.Flush(io.Discard))

	var out byteCounter
	var written int64
	b.ReportAllocs()
	for b.Loop() {
		out.n = 0
		paragraph(s)
		testcheck.NoError(b, s.Flush(&out))
		written += int64(out.n)
	}
	b.ReportMetric(float64(written)/float64(b.N), "wire-bytes/frame")
}

func BenchmarkFrameThatChangedOneRow(b *testing.B) {
	// A streamed token changes one row. This is what that costs against a screen
	// the terminal is already showing.
	s := grid.NewScreen(120, 40)
	paragraph(s)
	_ = s.Flush(io.Discard)

	b.ReportAllocs()
	i := 0
	for b.Loop() {
		v := paragraph(s)
		i++
		v.Text(0, 20, strings.Repeat("x", i%40+1), grid.Style{})
		_ = s.Flush(io.Discard)
	}
}

func BenchmarkFullRepaint(b *testing.B) {
	// What the diff is being compared against: every cell, every frame.
	s := grid.NewScreen(120, 40)

	b.ReportAllocs()
	for b.Loop() {
		s.Invalidate()
		paragraph(s)
		_ = s.Flush(io.Discard)
	}
}

func BenchmarkDrawingText(b *testing.B) {
	// Every frame goes through this, and a grapheme walk per cell is the price of
	// never splitting a wide cluster.
	s := grid.NewSurface(120, 40)
	const line = "the quick brown fox 中文 with a combining é and an emoji 🙂"

	b.ReportAllocs()
	for b.Loop() {
		v := s.View()
		for y := range 40 {
			v.Text(0, y, line, grid.Style{})
		}
	}
}

func BenchmarkEncodeRow(b *testing.B) {
	s := grid.NewSurface(120, 1)
	s.View().Text(0, 0, strings.Repeat("ab", 60), grid.Style{FG: grid.RGBColor(1, 2, 3)})
	row := s.Row(0)

	b.ReportAllocs()
	for b.Loop() {
		_ = grid.EncodeRow(row, grid.TrueColor)
	}
}

// BenchmarkComplexFrameThatChangedNothing keeps the expensive cell invariants in
// one product-shaped frame: wide and combining graphemes, a hyperlink, styled text,
// and a terminal-owned painted region. The second and later frames must preserve all
// of them without repainting the picture or writing a byte.
func BenchmarkComplexFrameThatChangedNothing(b *testing.B) {
	s := grid.NewScreen(120, 40)
	picture := benchmarkPicture{}
	complexFrame(s, picture)
	testcheck.NoError(b, s.Flush(io.Discard))

	var out byteCounter
	var written int64
	b.ReportAllocs()
	for b.Loop() {
		out.n = 0
		complexFrame(s, picture)
		testcheck.NoError(b, s.Flush(&out))
		written += int64(out.n)
	}
	b.ReportMetric(float64(written)/float64(b.N), "wire-bytes/frame")
}

// A screen of wide text redrawn unchanged, which is every frame of a transcript
// in a CJK language that only moved its cursor.
func BenchmarkCJKFrameThatChangedNothing(b *testing.B) {
	s := grid.NewScreen(120, 40)
	row := strings.Repeat("终端界面框架", 10)
	draw := func() {
		v := s.Frame()
		for y := range 40 {
			v.Text(0, y, row, grid.Style{})
		}
	}
	draw()
	testcheck.NoError(b, s.Flush(io.Discard))
	b.ReportAllocs()
	for b.Loop() {
		draw()
		testcheck.NoError(b, s.Flush(io.Discard))
	}
}

func complexFrame(s *grid.Screen, picture benchmarkPicture) {
	v := s.Frame()
	line := coretext.Line{
		{Text: "状态 e\u0301lan 🙂 ", Style: grid.Style{FG: grid.RGBColor(0x70, 0xC0, 0xFF)}},
		{Text: "documentation", Style: grid.Style{Attr: grid.Underline}, Link: "https://example.test/docs"},
	}
	for y := range 40 {
		line.Draw(v, 0, y)
	}
	v.Paint(grid.Area(84, 3, 116, 15), 42, picture)
}

type byteCounter struct{ n int }

func (w *byteCounter) Write(p []byte) (int, error) {
	w.n += len(p)
	return len(p), nil
}

type benchmarkPicture struct{}

func (benchmarkPicture) Paint(w grid.PaintContext) error {
	_, err := io.WriteString(w, "<image>")
	return err
}

func (benchmarkPicture) Erase(w grid.PaintContext) error {
	_, err := io.WriteString(w, "</image>")
	return err
}
