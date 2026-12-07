package markdown_test

import (
	"context"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestDisplayMathUsesTheConsumerRenderer(t *testing.T) {
	var source string
	appearance := look()
	appearance.RenderMath = func(_ context.Context, got string, _ grid.Drawable) (grid.Drawable, error) {
		source = got
		return text.NewBlock(text.BlockConfig{Lines: []text.Line{
			text.Of("numerator", grid.Style{}),
			text.Of("─────────", grid.Style{}),
			text.Of("denominator", grid.Style{}),
		}}), nil
	}
	doc := mustRender(t, "before\n\n$$\n\\frac{a}{b}\n$$\n\nafter", appearance)

	if source != `\frac{a}{b}` {
		t.Fatalf("math source = %q", source)
	}
	equal(t, rows(t, 20, doc), []string{
		"before", "", "numerator", "─────────", "denominator", "", "after",
	})
}

func TestMathFenceUsesTheSameRenderer(t *testing.T) {
	var calls []string
	appearance := look()
	appearance.RenderMath = func(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
		calls = append(calls, source)
		return text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of("formula", grid.Style{})}}), nil
	}
	doc := mustRender(t, "```math\nx^2\n```\n\n$$\ny^2\n$$", appearance)

	if !slices.Equal(calls, []string{"x^2", "y^2"}) {
		t.Fatalf("math calls = %q", calls)
	}
	equal(t, rows(t, 20, doc), []string{"formula", "", "formula"})
}

// The source is clipped like a drawn formula: reflowing it would scatter the
// columns of an aligned formula across rows.
func TestMathWithoutARendererShowsItsSource(t *testing.T) {
	equal(t, render(t, 20, "$$\nx^2 + y^2\n$$"), []string{"x^2 + y^2"})
	equal(t, render(t, 3, "```math\nx^2+y^2\n```"), []string{"x^2"})
	declining := look()
	declining.RenderMath = func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
		return nil, markdown.ErrUnhandled
	}
	equal(t, rows(t, 3, mustRender(t, "$$\nx^2+y^2\n$$", declining)), []string{"x^2"})
}

func TestEmptyMathRenderingIsDifferentFromDeclining(t *testing.T) {
	appearance := look()
	appearance.RenderMath = func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
		return text.NewBlock(text.BlockConfig{Lines: []text.Line{}}), nil
	}
	doc := mustRender(t, "$$\nx^2 + y^2\n$$", appearance)

	blocks := doc.Blocks()
	if len(blocks) != 1 {
		t.Fatalf("blocks = %d, want 1", len(blocks))
	}
	if got := blocks[0].HeightForWidth(20); got != 0 {
		t.Fatalf("empty rendering measures %d rows, want 0", got)
	}
	if got := blocks[0].Rows(20); len(got) != 0 {
		t.Fatalf("empty rendering has %d rows, want 0", len(got))
	}
}

func TestDisplayMathDelimitersOccupyTheirOwnLines(t *testing.T) {
	appearance := look()
	appearance.RenderMath = func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
		return text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of("formula", grid.Style{})}}), nil
	}
	// Inline dollars and four-space indentation remain ordinary Markdown. Treating
	// either as a display extension would make prose or indented code disappear.
	equal(t, rows(t, 30, mustRender(t, "before $$ x $$ after", appearance)), []string{"before $$ x $$ after"})
	equal(t, rows(t, 30, mustRender(t, "    $$\n    x\n    $$", appearance)), []string{"$$", "x", "$$"})
}

func TestMathLayoutIsClippedRatherThanReflowed(t *testing.T) {
	appearance := look()
	appearance.RenderMath = func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
		return text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of("abcdef", grid.Style{})}}), nil
	}
	doc := mustRender(t, "$$\nx\n$$", appearance)

	if got := doc.HeightForWidth(3); got != 1 {
		t.Fatalf("HeightForWidth(3) = %d, want one fixed row", got)
	}
	equal(t, rows(t, 3, doc), []string{"abc"})
}

func TestMathRendererOutputIsOwned(t *testing.T) {
	line := text.Of("formula", grid.Style{})
	appearance := look()
	appearance.RenderMath = func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
		return text.NewBlock(text.BlockConfig{Lines: []text.Line{line}}), nil
	}
	doc := mustRender(t, "$$\nx\n$$", appearance)
	line[0].Text = "changed"

	equal(t, rows(t, 20, doc), []string{"formula"})
}

func TestDisplayMathChecksEachFenceAtItsOwnIndent(t *testing.T) {
	for _, tc := range []struct{ source, body string }{
		{"  $$\nab$$\n$$\nafter", "ab$$"},
		{"$$\nx\n    $$\ny\n  $$\nafter", "x\n    $$\ny"},
		{"> $$\n> x\n>     $$\n> y\n> $$\nafter", "x\n    $$\ny"},
	} {
		var body string
		var look markdown.Look
		look.RenderMath = func(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
			body = source
			return nil, markdown.ErrUnhandled
		}
		doc := mustRender(t, tc.source, look)
		blocks := doc.Blocks()
		if len(blocks) != 2 || body != tc.body {
			t.Fatalf("%q: %d blocks, math body %q, want %q followed by prose", tc.source, len(blocks), body, tc.body)
		}
		if prose := blocks[1].Rows(20); len(prose) != 1 || prose[0].Content.String() != "after" {
			t.Errorf("trailing prose = %v", prose)
		}
	}
}
