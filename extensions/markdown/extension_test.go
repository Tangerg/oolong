package markdown_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/content"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestLookUnknownExtensionsPanicWithoutChangingRenderers(t *testing.T) {
	var appearance markdown.Look
	var invoked []markdown.Extension
	var invalidInvocations int
	want := []markdown.Extension{markdown.FencedCode, markdown.DisplayMath}
	for _, extension := range want {
		appearance.SetRenderer(extension, func(string, string) (grid.Drawable, error) {
			invoked = append(invoked, extension)
			return nil, markdown.ErrUnhandled
		})
	}
	for _, extension := range []markdown.Extension{0, markdown.DisplayMath + 1, 255} {
		for _, operation := range []struct {
			name     string
			renderer markdown.ExtensionRenderer
		}{
			{name: "remove"},
			{name: "register", renderer: func(string, string) (grid.Drawable, error) {
				invalidInvocations++
				return drawing{}, nil
			}},
		} {
			t.Run(strconv.Itoa(int(extension))+"/"+operation.name, func(t *testing.T) {
				invalidInvocations = 0
				func() {
					defer func() {
						if recover() == nil {
							t.Error("unrecognized extension was accepted")
						}
					}()
					appearance.SetRenderer(extension, operation.renderer)
				}()
				if invalidInvocations != 0 {
					t.Fatal("rejected renderer was invoked")
				}
				invoked = nil
				_ = mustRender(t, "```custom\nsource\n```\n\n$$\nx\n$$", appearance)
				if !slices.Equal(invoked, want) {
					t.Fatalf("invalid registration changed the active renderers: %v", invoked)
				}
			})
		}
	}
	appearance.SetRenderer(markdown.FencedCode, nil)
	invoked = nil
	_ = mustRender(t, "```custom\nsource\n```\n\n$$\nx\n$$", appearance)
	if !slices.Equal(invoked, []markdown.Extension{markdown.DisplayMath}) {
		t.Fatalf("valid removal changed the remaining renderer: %v", invoked)
	}
}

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
	appearance.SetRenderer(markdown.FencedCode, func(string, string) (grid.Drawable, error) { calls++; return drawing{}, nil })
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
			appearance.SetRenderer(markdown.FencedCode, func(string, string) (grid.Drawable, error) { return tt.result, tt.err })
			doc, err := markdown.Render("```custom\nsource\n```", appearance)
			if (err != nil) != tt.wantError {
				t.Fatalf("error=%v", err)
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
	appearance.SetRenderer(markdown.FencedCode, func(string, string) (grid.Drawable, error) { calls++; return drawing{}, failure })
	renderer := markdown.NewRenderer(markdown.RendererConfig{Look: appearance})
	doc, err := content.NewStreamDocument(content.StreamConfig{Format: markdown.Format})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Append([]byte("```custom\nx\n```\n")); err != nil {
		t.Fatal(err)
	}
	if err := doc.Accept(doc.Snapshot().Prepare(context.Background(), renderer)); err != nil {
		t.Fatal(err)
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
		t.Fatal(err)
	}
	if err := doc.Accept(doc.Snapshot().Prepare(context.Background(), renderer)); err != nil {
		t.Fatal(err)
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
	appearance.SetRenderer(markdown.FencedCode, func(string, string) (grid.Drawable, error) { return drawing{}, nil })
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
	appearance.SetRenderer(markdown.FencedCode, func(string, string) (grid.Drawable, error) { return nil, errors.Join(markdown.ErrUnhandled, failure) })
	doc, err := markdown.Render("```custom\nsource\n```", appearance)
	if !errors.Is(err, failure) {
		t.Fatal("joined failure was suppressed")
	}
	equal(t, rows(t, 20, doc), []string{"source"})
}

func TestExtensionFailuresKeepIdentityAndQuoteTerminalData(t *testing.T) {
	failure := errors.New("adapter failed\x1b]52;c;ZA==\x07")
	appearance := look()
	appearance.SetRenderer(markdown.FencedCode, func(string, string) (grid.Drawable, error) { return nil, failure })
	_, err := markdown.Render("~~~lang\x1b[2J\nsource\n~~~", appearance)
	if !errors.Is(err, failure) || strings.ContainsAny(err.Error(), "\x1b\x07") {
		t.Fatalf("extension error = %q", err)
	}
}

func TestNestedParserFailurePreservesOuterDocument(t *testing.T) {
	var look markdown.Look
	look.SetRenderer(markdown.FencedCode, func(string, string) (grid.Drawable, error) {
		return nil, markdown.ErrBlockNestingLimit
	})
	render := markdown.NewRenderer(markdown.RendererConfig{Look: look})
	body, err := render(t.Context(), "before\n\n```custom\nsource\n```")
	var located *markdown.ExtensionError
	if !errors.As(err, &located) || located.Block != 1 || !errors.Is(err, markdown.ErrBlockNestingLimit) {
		t.Fatalf("extension diagnostic = %v", err)
	}
	if body == nil || body.HeightForWidth(20) != 3 {
		t.Fatal("nested parse failure discarded readable outer content")
	}
}
