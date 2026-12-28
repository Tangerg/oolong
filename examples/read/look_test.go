package main

import (
	"testing"

	"github.com/Tangerg/oolong/examples/internal/codelook"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestFencedCodeIsHighlightedThroughMarkdown(t *testing.T) {
	code, err := codelook.New(grid.Ground{})
	if err != nil {
		t.Fatalf("codelook.New: %v", err)
	}
	doc, err := markdown.Render(t.Context(), "```go\nvar x = 1\n```", documentLook(kit.Dark(kit.Unicode()), code, "en_US.UTF-8"))
	if err != nil {
		t.Fatalf("markdown.Render: %v", err)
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
