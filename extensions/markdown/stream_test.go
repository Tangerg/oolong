package markdown_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
)

func preparedStream(tb testing.TB, source string, chunk int, renderer content.Renderer) grid.Drawable {
	tb.Helper()
	doc, err := content.NewStreamDocument(content.StreamConfig{})
	if err != nil {
		tb.Fatal(err)
	}
	for at := 0; at < len(source); at += chunk {
		if err := doc.Append([]byte(source[at:min(at+chunk, len(source))])); err != nil {
			tb.Fatal(err)
		}
		if err := doc.Accept(doc.Snapshot().Prepare(context.Background(), renderer)); err != nil {
			tb.Fatal(err)
		}
		if doc.Current().State != content.Receiving {
			tb.Fatal("provisional source became permanent")
		}
	}
	if err := doc.End(nil); err != nil {
		tb.Fatal(err)
	}
	if doc.Current().State != content.Finalizing {
		tb.Fatal("source completion reused a provisional parse")
	}
	if err := doc.Accept(doc.Snapshot().Prepare(context.Background(), renderer)); err != nil {
		tb.Fatal(err)
	}
	if doc.Current().State != content.Final {
		tb.Fatalf("final state = %+v", doc.Current())
	}
	return doc.Current().Body
}

func captured(tb testing.TB, body grid.Drawable, width int) [][]grid.Cell {
	tb.Helper()
	frozen, err := grid.Capture(grid.CaptureConfig{Content: body, Width: width})
	if err != nil {
		tb.Fatal(err)
	}
	rows, err := frozen.Rows(width)
	if err != nil {
		tb.Fatal(err)
	}
	return rows
}

func TestStreamingFinalSemanticsEqualWholeSource(t *testing.T) {
	sources := []string{
		"[earlier][ref]\n\nsecond\n\n[ref]: https://example.test/final\n",
		"[h**t&#1;**\u200dtps://trusted.example][ref]\n\n[ref]: https://evil.example\n",
		"[A B]: /first\n\nfirst\n\n[a  b]: /second\n\n[link][a b]\n",
		"- ```\n  first\n\n  *second*\n  ```\n\nafter\n",
		"```\nfirst\n    ```\n\n*second*\n```\n\nafter\n",
		"```{.python caption=\"x\"}\none\n\ntwo\n```\n\nafter\n",
		"> ```\n> one\n>\n> two\n> ```\n\nafter\n",
		"- step\n\n      ```\n      one\n\n      two\n      ```\n\nafter\n",
		"<div>\n\n```\none\n\ntwo\n```\n\n</div>\n\nafter\n",
		"$$\na\n\nb\n$$\n\nafter\n",
		"a paragraph\n\n```go\nfmt.Println()\n```\n\nafter\n",
		"1. first\n\n1. second\n\n1. third\n\nafter\n",
		"1. first\n\n1.\n\n1. third\n\nafter\n",
		"- group\n\n  1. first\n\n  1. second\n\n  1. third\n\nafter\n",
		"> 1. first\n>\n> 1. second\n>\n> 1. third\n\nafter\n",
		"# title\n\none\n\n- a\n- b\n\ntwo\n",
		"<!--\n\n-->\n\nafter\n", "<?\n\n?>\n\nafter\n",
		"<![CDATA[\n\n]]>\n\nafter\n", "<script>\n\n</script>\n\nafter\n",
		"before\n\n<script>\nhidden\n\nnot prose\n</script>\n\nafter\n",
		"<!-- comment\n\nnot prose\n-->\n\nafter\n",
		"```a`b\n\nparagraph\n\nnext\n", "<!--\n```\n-->\n\nparagraph\n",
		"中👩‍💻文\xe2\x80", "first\r\n\r\nsecond\r\n", "first\r\rsecond\r",
	}
	renderer := look().Renderer()
	for _, source := range sources {
		whole, err := renderer(context.Background(), source, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := captured(t, whole, 40)
		for _, chunk := range []int{1, 3, 7, 17, len(source)} {
			got := captured(t, preparedStream(t, source, chunk, renderer), 40)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("chunk %d source %q:\n%+v\nwant\n%+v", chunk, source, got, want)
			}
		}
	}
}

func TestLateReferenceRevisesProvisionalContent(t *testing.T) {
	doc, err := content.NewStreamDocument(content.StreamConfig{})
	if err != nil {
		t.Fatal(err)
	}
	renderer := markdown.Look{}.Renderer()
	if err := doc.Append([]byte("[label][target]\n\n")); err != nil {
		t.Fatal(err)
	}
	if err := doc.Accept(doc.Snapshot().Prepare(context.Background(), renderer)); err != nil {
		t.Fatal(err)
	}
	preview := captured(t, doc.Current().Body, 40)
	if preview[0][0].Link != "" || doc.Current().State != content.Receiving {
		t.Fatal("preview invented a permanent link")
	}
	if err := doc.Append([]byte("[target]: https://example.test/late\n")); err != nil {
		t.Fatal(err)
	}
	if err := doc.End(nil); err != nil {
		t.Fatal(err)
	}
	if err := doc.Accept(doc.Snapshot().Prepare(context.Background(), renderer)); err != nil {
		t.Fatal(err)
	}
	final := captured(t, doc.Current().Body, 40)
	if final[0][0].Link != "https://example.test/late" || doc.Current().State != content.Final {
		t.Fatal("final parse lost late reference")
	}
}

func TestRendererOwnsAppearanceAndDoesNotShareDocumentState(t *testing.T) {
	headings := []grid.Style{{Attr: grid.Bold}}
	appearance := markdown.Look{Headings: headings}
	renderer := appearance.Renderer()
	headings[0] = grid.Style{Attr: grid.Italic}
	first, err := renderer(context.Background(), "# first\n\n[ref]: /previous\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := renderer(context.Background(), "[link][ref]\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !captured(t, first, 40)[0][0].Style.Attr.Has(grid.Bold) {
		t.Fatal("caller changed captured look")
	}
	if captured(t, second, 40)[0][0].Link != "" {
		t.Fatal("references leaked between documents")
	}
}

// A streamed reply must not have an extension render code again on every
// revision: a block can no longer change once the next one has opened, an item
// of a list once the next item has, whether a blank line inside an item or one
// between items makes the list loose, and a block in a quotation likewise.
func TestCodeIsNotRenderedAgainOnceTheNextBlockOrItemOpens(t *testing.T) {
	var rendered []string
	look := markdown.Look{RenderCode: func(_ context.Context, _, source string) (grid.Drawable, error) {
		rendered = append(rendered, source)
		return nil, markdown.ErrUnhandled
	}}
	render := look.Renderer()
	for _, stream := range []struct{ source, opened string }{
		{"[ref]: https://example.test/\n\n```go\nfirst\n```\n[see][ref]\n\nmore\n", "[see][ref]\n"},
		{"> [ref]: /url\n\n```go\nfirst\n```\n[see][ref]\n\nend\n", "[see][ref]\n"},
		{"1. one\n\n   ```go\n   first\n   ```\n2. two\n\n   ```go\n   second\n   ```\n3. three", "2. two\n"},
		{"1. one\n   ```go\n   first\n   ```\n\n2. two\n   ```go\n   second\n   ```\n\n3. three", "2. two\n"},
		{"1. one\n   ```go\n   first\n   ```\n2. two\n   ```go\n   second\n   ```\n3. three", "2. two\n"},
		{"```go\nfirst\n```\n1. one\n\n   two\n2. three\n10. four", "1. one\n"},
		{"> ```go\n> first\n> ```\n> two\n>\n> ```go\n> second\n> ```\n> three", "> two\n"},
		{"> ```go\n> first\n> ```\n>\t#\n> two\n>\n>\tthird\n", ">\t#\n"},
	} {
		opened := strings.Index(stream.source, stream.opened) + len(stream.opened)
		var earlier grid.Drawable
		for at := 1; at <= len(stream.source); at++ {
			rendered = rendered[:0]
			body, err := render(t.Context(), stream.source[:at], earlier)
			if err != nil {
				t.Fatal(err)
			}
			if at > opened && slices.Contains(rendered, "first") {
				t.Fatalf("rendering %q rendered the first code again", stream.source[:at])
			}
			earlier = body
		}
	}
}

func TestStreamKeepsItsOwnExtensionDiagnostics(t *testing.T) {
	failure := errors.New("highlight failed")
	render := markdown.Look{RenderCode: func(context.Context, string, string) (grid.Drawable, error) {
		return nil, failure
	}}.Incremental()
	const source = "```go\nfirst\n```\n\nnext\n"
	earlier, err := render(t.Context(), source, nil)
	first, ok := errors.AsType[*markdown.ExtensionError](err)
	if !ok || first.Block != 0 || !errors.Is(first, failure) {
		t.Fatalf("initial diagnostic = %v", err)
	}
	first.Block = 42
	first.Info = "edited"
	_, err = render(t.Context(), source+"\nmore\n", earlier)
	got, ok := errors.AsType[*markdown.ExtensionError](err)
	if !ok || got.Block != 0 || got.Info != "go" || !errors.Is(got, failure) {
		t.Fatalf("caller edits changed the next revision's diagnostic to %v", err)
	}
}

func TestStreamBudgetRefusesWithoutChangingLanguageOrSource(t *testing.T) {
	doc, err := content.NewStreamDocument(content.StreamConfig{MaxSourceBytes: 8})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Append([]byte("**bold")); err != nil {
		t.Fatal(err)
	}
	snapshot := doc.Snapshot()
	if err := doc.Append([]byte(strings.Repeat("x", 9))); !errors.Is(err, content.ErrSourceLimit) {
		t.Fatalf("limit error = %v", err)
	}
	if doc.Snapshot().Revision() != snapshot.Revision() || doc.Snapshot().Text() != snapshot.Text() {
		t.Fatal("refused bytes altered the document")
	}
}

// The label is an external contract: registries and documents written outside this
// module name Markdown by this exact spelling.
func TestFormatIsTheMarkdownLabel(t *testing.T) {
	if markdown.Format != "markdown" {
		t.Fatalf("Format = %q", markdown.Format)
	}
}
