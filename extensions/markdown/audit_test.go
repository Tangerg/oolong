package markdown_test

import (
	"context"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"

	"github.com/Tangerg/oolong/extensions/markdown"
)

func TestMarkdownTextFollowsSemanticNormalization(t *testing.T) {
	for _, test := range [][2]string{
		{`\*literal\* &amp; &#20013;`, "*literal* & 中"},
		{"`one\ntwo`", "one two"},
		{"`&amp;`", "&amp;"},
		{`\&amp;`, "&amp;"},
		{"![a\nb](url)", "[a b]"},
		{"&notit; &#00000065; &#x0000041;", "&notit; &#00000065; &#x0000041;"},
		{"&#65; &#x42; &amp;lt;", "A B &lt;"},
	} {
		got := render(t, 60, test[0])
		if len(got) != 1 || got[0] != test[1] {
			t.Fatalf("%q: %q, want %q", test[0], got, test[1])
		}
	}
}

func TestSourceNormalizationPrecedesEveryMarkdownSyntax(t *testing.T) {
	for _, test := range []struct{ name, source, want string }{
		{"prose", "before\x00after", "before�after"},
		{"code span", "`before\x00after`", "before�after"},
		{"fenced code", "```\nbefore\x00after\n```", "before�after"},
		{"indented code", "    before\x00after", "before�after"},
		{"image label", "![before\x00after](image.png)", "[before�after]"},
		{"reference identity", "[kept][a\x00b]\n\n[a�b]: /target", "kept"},
	} {
		t.Run(test.name, func(t *testing.T) {
			rows := render(t, 60, test.source)
			if !slices.Equal(rows, []string{test.want}) {
				t.Fatalf("Render(%q) = %q, want %q", test.source, rows, test.want)
			}
		})
	}
}

func TestExtensionPreparationReceivesTheNormalizedSource(t *testing.T) {
	var language, code, formula string
	look := markdown.Look{
		RenderCode: func(_ context.Context, info, source string) (grid.Drawable, error) {
			language, code = info, source
			return nil, markdown.ErrUnhandled
		},
		RenderMath: func(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
			formula = source
			return nil, markdown.ErrUnhandled
		},
	}
	_ = mustRender(t, "```a\x00b\r\nbefore\x00after\r\n```\n\n$$\r\nbefore\x00after\r\n$$", look)
	if language != "a�b" || code != "before�after" || formula != code {
		t.Fatalf("language %q, code %q, formula %q", language, code, formula)
	}
}

func TestFenceInfoHasSemanticTextButCodeKeepsItsSource(t *testing.T) {
	for _, info := range []string{"go&#108;ang", `go\+\+`} {
		look := look()
		var gotInfo, gotSource string
		look.RenderCode = func(_ context.Context, info, source string) (grid.Drawable, error) {
			gotInfo, gotSource = info, source
			return text.NewBlock(text.BlockConfig{}), nil
		}
		if _, err := markdown.Render(t.Context(), "```"+info+"\n&amp; \\x\n```", look); err != nil {
			t.Fatal(err)
		}
		want := "golang"
		if info == `go\+\+` {
			want = "go++"
		}
		if gotInfo != want || gotSource != "&amp; \\x" {
			t.Fatalf("info=%q source=%q", gotInfo, gotSource)
		}
	}
}

func TestLinkedImageKeepsItsLabelAndOuterDestination(t *testing.T) {
	for _, tc := range []struct{ source, shown, destination string }{
		{"[![badge](https://example.test/badge.png)](https://example.test/project)", "[badge]", "https://example.test/project"},
		{"![badge](https://example.test/badge.png)", "[badge]", "https://example.test/badge.png"},
		{"[![<ada@example.test>](https://example.test/badge.png)](https://example.test/project)", "[ada@example.test] (https://example.test/project)", ""},
		{"![<ada@example.test>](https://example.test/badge.png)", "[ada@example.test] (https://example.test/badge.png)", ""},
		{"[![<ada@example.test>](https://example.test/badge.png)]()", "[ada@example.test]", ""},
	} {
		doc := mustRender(t, tc.source, markdown.Look{})
		rows := doc.Rows(120)
		if len(rows) != 1 || rows[0].Content.String() != tc.shown {
			t.Fatalf("image label: %+v", rows)
		}
		surface := grid.NewSurface(120, 1)
		doc.Draw(surface.View())
		if got := cellAt(surface, 0, 0).Link; got != tc.destination {
			t.Errorf("%s points at %q, want %q", tc.source, got, tc.destination)
		}
	}
}

func TestFenceInfoDispatchesOnTheFirstWord(t *testing.T) {
	type call struct {
		kind markdown.Extension
		info string
	}
	want := []call{{markdown.FencedCode, "go"}, {markdown.DisplayMath, ""}}
	for _, sep := range []string{" ", "\t"} {
		var calls []call
		var appearance markdown.Look
		appearance.RenderCode = func(_ context.Context, info, _ string) (grid.Drawable, error) {
			calls = append(calls, call{markdown.FencedCode, info})
			return nil, markdown.ErrUnhandled
		}
		appearance.RenderMath = func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
			calls = append(calls, call{kind: markdown.DisplayMath})
			return nil, markdown.ErrUnhandled
		}
		_ = mustRender(t, "~~~go"+sep+"example\nx\n~~~\n\n~~~math"+sep+"display\ny\n~~~", appearance)
		if !slices.Equal(calls, want) {
			t.Errorf("separator %q dispatched %v, want %v", sep, calls, want)
		}
	}
}
