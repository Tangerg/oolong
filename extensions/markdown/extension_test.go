package markdown_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/content"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

type drawing struct{}

func (drawing) HeightForWidth(width int) int {
	if width <= 0 {
		return 0
	}
	return 2
}

func (drawing) Draw(v grid.View) {
	text.Of("diagram", grid.Style{}).Draw(v, 0, 0)
	text.Of("second", grid.Style{}).Draw(v, 0, 1)
}

func TestEmbeddedDrawableRetainsDrawingAndBlankTextRows(t *testing.T) {
	appearance := look()
	calls := 0
	appearance.RenderCode = func(context.Context, string, string) (grid.Drawable, error) { calls++; return drawing{}, nil }
	doc := mustRender(t, "> ```mermaid\n> graph TD\n> ```\n\nafter", appearance)
	equal(t, rows(t, 12, doc), []string{"│ diagram", "│ second", "", "after"})
	projected := doc.Rows(12)
	if len(projected) != doc.HeightForWidth(12) || projected[0].Content.String() != "" || projected[0].Offset != 2 {
		t.Fatalf("projection=%+v", projected)
	}
	for _, width := range []int{0, 1, 2, 3, 20} {
		if got := len(doc.Rows(width)); got != doc.HeightForWidth(width) {
			t.Fatalf("width %d projection height %d", width, got)
		}
	}
	if calls != 1 {
		t.Fatalf("layout invoked renderer %d times", calls)
	}
}

func TestExtensionErrorsKeepReadableContentAndIdentity(t *testing.T) {
	failure := errors.New("backend unavailable")
	for _, tt := range []struct {
		name      string
		result    grid.Drawable
		err       error
		wantError bool
		want      string
	}{
		{name: "failed", err: failure, wantError: true, want: "source"},
		{name: "partial", result: text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of("partial", grid.Style{})}}), err: failure, wantError: true, want: "partial"},
		{name: "nil", wantError: true, want: "source"},
		{name: "typed nil", result: (*text.Block)(nil), wantError: true, want: "source"},
		{name: "decline", err: markdown.ErrUnhandled, want: "source"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			appearance := look()
			appearance.RenderCode = func(context.Context, string, string) (grid.Drawable, error) { return tt.result, tt.err }
			doc, err := markdown.Render(t.Context(), "```custom\nsource\n```", appearance)
			if (err != nil) != tt.wantError {
				t.Fatalf("error=%v", err)
			}
			if tt.wantError && tt.err == nil && !errors.Is(err, content.ErrInvalidResult) {
				t.Fatalf("missing content diagnostic = %v", err)
			}
			if errors.Is(tt.err, failure) && !errors.Is(err, failure) {
				t.Fatal("lost error identity")
			}
			if err != nil {
				var extension *markdown.ExtensionError
				if !errors.As(err, &extension) || extension.Block != 0 || extension.Info != "custom" {
					t.Fatalf("location=%+v", extension)
				}
			}
			equal(t, rows(t, 20, doc), []string{tt.want})
		})
	}
}

func TestPreparedDocumentKeepsErrorsAndChildrenStable(t *testing.T) {
	failure := errors.New("broken extension")
	calls := 0
	appearance := look()
	appearance.RenderCode = func(context.Context, string, string) (grid.Drawable, error) { calls++; return drawing{}, failure }
	renderer := appearance.Renderer()
	doc, err := content.NewStreamDocument(content.StreamConfig{})
	if err != nil {
		t.Fatalf("content.NewStreamDocument: %v", err)
	}
	if err := doc.Append([]byte("```custom\nx\n```\n")); err != nil {
		t.Fatalf("doc.Append: %v", err)
	}
	if err := doc.Accept(doc.Snapshot().Prepare(t.Context(), renderer)); err != nil {
		t.Fatalf("doc.Accept: %v", err)
	}
	first := doc.Current()
	if !errors.Is(first.PrepareError, failure) || calls != 1 {
		t.Fatalf("result error=%v calls=%d", first.PrepareError, calls)
	}
	_ = doc.Current().Body.HeightForWidth(20)
	_ = doc.Current().Body.HeightForWidth(30)
	if calls != 1 {
		t.Fatal("read or layout reran renderer")
	}
	if err := doc.End(nil); err != nil {
		t.Fatalf("doc.End: %v", err)
	}
	if err := doc.Accept(doc.Snapshot().Prepare(t.Context(), renderer)); err != nil {
		t.Fatalf("doc.Accept: %v", err)
	}
	if doc.Current().State != content.Partial || !errors.Is(doc.Current().PrepareError, failure) {
		t.Fatalf("final result = %+v", doc.Current())
	}
	firstRows := captured(t, first.Body, 20)
	if firstRows[0][0].Content() != "d" {
		t.Fatal("later preparation changed prior result")
	}
}

func TestNestedListDrawableKeepsIndentationAndClipsAtNarrowWidths(t *testing.T) {
	appearance := look()
	appearance.RenderCode = func(context.Context, string, string) (grid.Drawable, error) { return drawing{}, nil }
	doc := mustRender(t, "- outer\n  - inner\n\n    ```mermaid\n    graph TD\n    ```", appearance)
	equal(t, rows(t, 20, doc), []string{"• outer", "  • inner", "", "    diagram", "    second"})
	for _, width := range []int{1, 3, 4, 5} {
		surface := grid.NewSurface(width, doc.HeightForWidth(width))
		doc.Draw(surface.View())
		if len(doc.Rows(width)) != doc.HeightForWidth(width) {
			t.Fatal("narrow projection and drawing differ")
		}
	}
}

func TestDeclineJoinedWithFailureDoesNotHideDiagnostic(t *testing.T) {
	failure := errors.New("failed after declining")
	appearance := look()
	appearance.RenderCode = func(context.Context, string, string) (grid.Drawable, error) {
		return nil, errors.Join(markdown.ErrUnhandled, failure)
	}
	doc, err := markdown.Render(t.Context(), "```custom\nsource\n```", appearance)
	if !errors.Is(err, failure) {
		t.Fatal("joined failure was suppressed")
	}
	equal(t, rows(t, 20, doc), []string{"source"})
}

func TestExtensionFailuresKeepIdentityAndQuoteTerminalData(t *testing.T) {
	failure := errors.New("adapter failed\x1b]52;c;ZA==\x07")
	appearance := look()
	appearance.RenderCode = func(context.Context, string, string) (grid.Drawable, error) { return nil, failure }
	_, err := markdown.Render(t.Context(), "~~~lang\x1b[2J\nsource\n~~~", appearance)
	if !errors.Is(err, failure) || strings.ContainsAny(err.Error(), "\x1b\x07") {
		t.Fatalf("extension error = %q", err)
	}
}

func TestNestedParserFailurePreservesOuterDocument(t *testing.T) {
	var look markdown.Look
	look.RenderCode = func(context.Context, string, string) (grid.Drawable, error) {
		return nil, markdown.ErrBlockNestingLimit
	}
	render := look.Renderer()
	body, err := render(t.Context(), "before\n\n```custom\nsource\n```", nil)
	var located *markdown.ExtensionError
	if !errors.As(err, &located) || located.Block != 1 || !errors.Is(err, markdown.ErrBlockNestingLimit) {
		t.Fatalf("extension diagnostic = %v", err)
	}
	if body == nil || body.HeightForWidth(20) != 3 {
		t.Fatal("nested parse failure discarded readable outer content")
	}
}

func TestCanceledRenderStopsBeforeTheNextPeer(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	stopped := errors.New("source replaced")
	failure := errors.New("code renderer failed")
	var appearance markdown.Look
	appearance.RenderCode = func(peer context.Context, _, _ string) (grid.Drawable, error) {
		cancel(stopped)
		if !errors.Is(context.Cause(peer), stopped) {
			t.Fatal("code renderer lost its caller cancellation")
		}
		return nil, failure
	}
	mathCalls := 0
	appearance.RenderMath = func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
		mathCalls++
		return drawing{}, nil
	}
	body, err := appearance.Renderer()(ctx, "```go\nx\n```\n\n$$\ny\n$$", nil)
	if body != nil || mathCalls != 0 || !errors.Is(err, stopped) || !errors.Is(err, failure) {
		t.Fatalf("body %T, math calls %d, error %v", body, mathCalls, err)
	}
}

func TestReplacingNestedEmbedsPreservesTheSourceAndPreparedLayout(t *testing.T) {
	calls := 0
	block := func(value string) grid.Drawable {
		return text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of(value, grid.Style{})}, Wrap: true})
	}
	appearance := look()
	appearance.RenderCode = func(_ context.Context, _, source string) (grid.Drawable, error) { calls++; return block(source), nil }
	doc, err := markdown.Render(t.Context(), "- ~~~a\n  first\n  ~~~\n\n> ~~~b\n> second\n> ~~~\n", appearance)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	before := strings.Join(rows(t, 24, doc), "\n")
	parts := doc.Embedded()
	if len(parts) != 2 || calls != 2 || !strings.Contains(before, "first") {
		t.Fatalf("embeds=%d calls=%d before=%q", len(parts), calls, before)
	}
	parts[0] = block("changed")
	next, err := doc.WithEmbedded(parts)
	if err != nil {
		t.Fatalf("doc.WithEmbedded: %v", err)
	}
	parts[0] = nil
	after := strings.Join(rows(t, 24, next), "\n")
	if calls != 2 || strings.Replace(before, "first", "changed", 1) != after || strings.Join(rows(t, 24, doc), "\n") != before {
		t.Fatalf("before=%q after=%q calls=%d", before, after, calls)
	}
	for _, invalid := range [][]grid.Drawable{parts, nil, append(doc.Embedded(), drawing{})} {
		if partial, err := doc.WithEmbedded(invalid); err == nil || partial != nil {
			t.Fatalf("accepted invalid replacement %v", invalid)
		}
	}
}

func TestIncrementalRetainsSettledExtensionAndItsError(t *testing.T) {
	failure := errors.New("extension failed")
	appearance := look()
	calls := 0
	appearance.RenderCode = func(context.Context, string, string) (grid.Drawable, error) {
		calls++
		return drawing{}, failure
	}
	prepare := appearance.Incremental()
	const prefix = "~~~custom\nvalue\n~~~\n\nnext\n"
	first, err := prepare(t.Context(), prefix, nil)
	if !errors.Is(err, failure) || first == nil {
		t.Fatalf("first render: %v", err)
	}
	before := first.HeightForWidth(20)
	next, err := prepare(t.Context(), prefix+"\n\nmore", first)
	if !errors.Is(err, failure) || calls != 1 || next == nil || next.HeightForWidth(20) <= before || first.HeightForWidth(20) != before {
		t.Fatalf("extended render calls=%d err=%v", calls, err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if result, err := prepare(canceled, "", next); result != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled render: %v", err)
	}
}
