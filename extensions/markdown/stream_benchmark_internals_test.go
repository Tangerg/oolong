package markdown

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

var (
	benchmarkDocument grid.Drawable
	benchmarkRows     []text.Row
	benchmarkHeight   int
)

func BenchmarkMarkdownSnapshotParsing(b *testing.B) {
	for _, size := range []int{256, 4 << 10, 64 << 10} {
		b.Run(fmt.Sprintf("source=%d", size), func(b *testing.B) {
			source := "```text\n" + strings.Repeat("streaming text ", size/15)
			renderer := Look{}.Renderer()
			b.SetBytes(int64(len(source)))
			b.ReportAllocs()
			for b.Loop() {
				var err error
				benchmarkDocument, err = renderer(context.Background(), source, nil)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkMarkdownPreparationPhases(b *testing.B) {
	const width, resizedWidth, viewportRows = 100, 80, 30
	for _, size := range []int{4 << 10, 16 << 10, 64 << 10, 256 << 10} {
		source := benchmarkMixedSource(size)
		b.Run(fmt.Sprintf("bytes=%d", len(source)), func(b *testing.B) {
			render := Look{}.Renderer()
			parse := func(b *testing.B) *Snapshot {
				b.Helper()
				body, err := render(b.Context(), source, nil)
				if err != nil {
					b.Fatal(err)
				}
				return body.(*Snapshot)
			}
			warm := func(b *testing.B) *Snapshot {
				b.Helper()
				doc := parse(b)
				if err := doc.PrepareWidth(b.Context(), width); err != nil {
					b.Fatal(err)
				}
				return doc
			}
			b.Run("parse", func(b *testing.B) {
				b.SetBytes(int64(len(source)))
				b.ReportAllocs()
				for b.Loop() {
					benchmarkDocument = parse(b)
				}
			})
			b.Run("geometry-cold", func(b *testing.B) {
				b.ReportAllocs()
				for range b.N {
					b.StopTimer()
					doc := parse(b)
					b.StartTimer()
					benchmarkHeight = doc.HeightForWidth(width)
				}
			})
			b.Run("text-rows-cold", func(b *testing.B) {
				b.ReportAllocs()
				for range b.N {
					b.StopTimer()
					doc := parse(b)
					doc.HeightForWidth(width)
					b.StartTimer()
					benchmarkRows = doc.Rows(width)
				}
			})
			b.Run("parse-and-prepare", func(b *testing.B) {
				b.SetBytes(int64(len(source)))
				b.ReportAllocs()
				for b.Loop() {
					benchmarkDocument = warm(b)
				}
			})
			b.Run("measure-warm", func(b *testing.B) {
				doc := warm(b)
				b.ReportAllocs()
				for b.Loop() {
					benchmarkHeight = doc.HeightForWidth(width)
				}
			})
			b.Run("text-rows-warm", func(b *testing.B) {
				doc := warm(b)
				b.ReportAllocs()
				for b.Loop() {
					benchmarkRows = doc.Rows(width)
				}
			})
			b.Run("viewport-draw-warm", func(b *testing.B) {
				doc := warm(b)
				surface := grid.NewSurface(width, viewportRows)
				b.ReportAllocs()
				for b.Loop() {
					doc.Draw(surface.View())
				}
			})
			b.Run("resize-and-prepare", func(b *testing.B) {
				doc := warm(b)
				nextWidth := resizedWidth
				b.ReportAllocs()
				for b.Loop() {
					if err := doc.PrepareWidth(b.Context(), nextWidth); err != nil {
						b.Fatal(err)
					}
					if nextWidth == width {
						nextWidth = resizedWidth
					} else {
						nextWidth = width
					}
				}
			})
		})
	}
}

func benchmarkMixedSource(size int) string {
	const section = "## Step\n\nThis paragraph explains a change with `inline code`, **bold** text and a [link](https://example.com).\n" +
		"It keeps going for a while so wrapping has something to do across a typical terminal width.\n\n" +
		"- first item with some words\n- second item with `code`\n  - nested item\n\n" +
		"```go\nfunc main() {\n\tfmt.Println(\"hello\")\n\tfor i := 0; i < 10; i++ {\n\t\tfmt.Println(i)\n\t}\n}\n```\n\n"
	var source strings.Builder
	for source.Len() < size {
		source.WriteString(section)
	}
	return source.String()
}

// Streaming a whole document in transport-sized chunks, preparing each revision
// at the reader's width as a UI owner would, measures what a reply costs end to end.
func BenchmarkMarkdownStreamedDocument(b *testing.B) {
	const width, chunk = 100, 64
	for _, size := range []int{16 << 10, 64 << 10} {
		benchmarkStream(b, benchmarkMixedSource(size), width, chunk)
	}
}

func benchmarkStream(b *testing.B, source string, width, chunk int) {
	b.Helper()
	b.Run(fmt.Sprintf("bytes=%d", len(source)), func(b *testing.B) {
		render := Look{}.Renderer()
		b.SetBytes(int64(len(source)))
		b.ReportAllocs()
		for b.Loop() {
			doc, err := content.NewStreamDocument(content.StreamConfig{})
			if err != nil {
				b.Fatal(err)
			}
			for at := 0; at < len(source); at += chunk {
				if err := doc.Append([]byte(source[at:min(at+chunk, len(source))])); err != nil {
					b.Fatal(err)
				}
				if err := doc.Accept(doc.Snapshot().Prepare(b.Context(), render)); err != nil {
					b.Fatal(err)
				}
				if err := grid.PrepareWidth(b.Context(), doc.Current().Body, width); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
}

// An open fence grows by lines that never change, so streaming a long one
// should cost about each revision's new lines, as any other block's text does.
func BenchmarkMarkdownStreamedFence(b *testing.B) {
	const width, chunk = 100, 64
	for _, size := range []int{16 << 10, 64 << 10} {
		var source strings.Builder
		source.WriteString("Intro paragraph.\n\n```go\n")
		for i := 0; source.Len() < size; i++ {
			fmt.Fprintf(&source, "\tvalue%d := compute(%d, \"some string literal\") // comment %d\n", i, i, i)
		}
		source.WriteString("```\n\nAfter the code.\n")
		benchmarkStream(b, source.String(), width, chunk)
	}
}

// A reply that is one long list or quotation grows by items or blocks that never
// change once the next one opens, so streaming it should cost about each
// revision's new ones, as a document of separate blocks does.
func BenchmarkMarkdownStreamedContainer(b *testing.B) {
	const width, chunk = 100, 64
	steps := func(i int) string {
		indent := strings.Repeat(" ", len(strconv.Itoa(i))+2)
		return fmt.Sprintf("%d. Step %d explains a change with `inline code` and **bold** text, long enough to wrap at a typical width.\n\n"+
			"%[3]s```go\n%[3]svalue%[1]d := compute(%[1]d)\n%[3]s```\n\n", i, i, indent)
	}
	bullets := func(i int) string {
		return fmt.Sprintf("- item %d with `code`, a [link](https://example.com) and words enough to wrap across the width\n  - nested %d\n", i, i)
	}
	quotation := func(i int) string {
		return fmt.Sprintf("> Paragraph %d of a long quotation with `code` and **bold** words that wrap across the width.\n>\n", i)
	}
	for _, stream := range []struct {
		name string
		item func(int) string
	}{{"steps", steps}, {"bullets", bullets}, {"quotation", quotation}} {
		b.Run(stream.name, func(b *testing.B) {
			for _, size := range []int{16 << 10, 64 << 10} {
				var source strings.Builder
				for i := 1; source.Len() < size; i++ {
					source.WriteString(stream.item(i))
				}
				benchmarkStream(b, source.String(), width, chunk)
			}
		})
	}
}
