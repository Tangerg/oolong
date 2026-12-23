package markdown

import (
	"testing"

	"github.com/yuin/goldmark/ast"
	gtext "github.com/yuin/goldmark/text"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/persistent"
)

func TestRendererDepthUsesAnExplicitStackAndPersistentRails(t *testing.T) {
	const depth = 32_768
	root := ast.NewDocument()
	var parent ast.Node = root
	for range depth {
		quote := ast.NewBlockquote()
		parent.AppendChild(parent, quote)
		parent = quote
	}
	paragraph := ast.NewParagraph()
	parent.AppendChild(parent, paragraph)
	paragraph.AppendChild(paragraph, sourceText(0, len("deep")))

	rendered := renderer{source: []byte("deep"), look: &Look{Glyphs: Glyphs{Bar: "|"}}, blocks: new(persistent.Builder[Block])}
	rendered.render(t.Context(), root)
	if rendered.blocks.Len() != 1 {
		t.Fatalf("blocks = %d, want 1", rendered.blocks.Len())
	}
	block := rendered.blocks.Sequence().At(0)
	if block.prefix.indent != depth*2 {
		t.Fatalf("indent = %d, want %d", block.prefix.indent, depth*2)
	}
	rails := 0
	for mark := block.prefix.rails; mark != nil; mark = mark.next {
		rails++
	}
	if rails != depth {
		t.Fatalf("rail segments = %d, want %d", rails, depth)
	}
	if got := block.lines()[0].String(); got != "deep" {
		t.Fatalf("text = %q, want deep", got)
	}
}

func TestInlineAndPlainWalkArbitraryASTDepthWithoutRecursion(t *testing.T) {
	const depth = 32_768
	root := ast.NewDocument()
	var parent ast.Node = root
	for range depth {
		emphasis := ast.NewEmphasis(1)
		parent.AppendChild(parent, emphasis)
		parent = emphasis
	}
	parent.AppendChild(parent, sourceText(0, len("deep")))

	rendered := renderer{source: []byte("deep"), look: &Look{}}
	lines := rendered.inline(root, grid.Style{})
	if len(lines) != 1 || lines[0].String() != "deep" {
		t.Fatalf("inline rendering = %v", lines)
	}
	if got := rendered.plain(root); got != "deep" {
		t.Fatalf("plain text = %q, want deep", got)
	}
}

func TestInlineRenderingDoesNotAllocatePerAdjacentNode(t *testing.T) {
	root := func(nodes int) ast.Node {
		document := ast.NewDocument()
		paragraph := ast.NewParagraph()
		document.AppendChild(document, paragraph)
		for range nodes {
			paragraph.AppendChild(paragraph, sourceText(0, 1))
		}
		return document
	}
	allocations := func(document ast.Node) float64 {
		return testing.AllocsPerRun(3, func() {
			lines := (&renderer{source: []byte("x"), look: &Look{}}).inline(document, grid.Style{})
			if len(lines) != 1 || len(lines[0]) != 1 {
				panic("inline writer did not compact adjacent nodes")
			}
		})
	}
	small := allocations(root(1 << 10))
	large := allocations(root(2 << 10))
	if large > small+6 {
		t.Fatalf("doubling adjacent nodes grew allocations from %.0f to %.0f", small, large)
	}
}

// sourceText is a text node over source[start:stop], the only kind of text node
// the configured parser produces.
func sourceText(start, stop int) *ast.Text { return ast.NewTextSegment(gtext.NewSegment(start, stop)) }
