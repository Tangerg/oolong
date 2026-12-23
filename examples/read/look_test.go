package main

import (
	"testing"

	"github.com/Tangerg/oolong/examples/internal/codelook"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/kit"
)

// The highlighter reaches Markdown through the real registration: a fenced Go
// block comes back with keyword and identifier styled apart.
func TestFencedCodeIsHighlightedThroughMarkdown(t *testing.T) {
	code, err := codelook.New(grid.Ground{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := markdown.Render(t.Context(), "```go\nvar x = 1\n```", documentLook(kit.Dark(kit.Unicode()), code, "en_US.UTF-8"))
	if err != nil {
		t.Fatal(err)
	}
	rows := doc.Rows(40)
	if len(rows) != 1 || rows[0].Content.String() != "var x = 1" {
		t.Fatalf("code rows = %+v", rows)
	}
	styles := map[grid.Style]bool{}
	for _, span := range rows[0].Content {
		styles[span.Style] = true
	}
	if len(styles) < 2 {
		t.Fatalf("fenced code kept one style %v; it was not highlighted", styles)
	}
}
