package markdown_test

import (
	"testing"

	"github.com/Tangerg/oolong/extensions/markdown"
)

func mustRender(tb testing.TB, source string, look markdown.Look) *markdown.Snapshot {
	tb.Helper()
	doc, err := markdown.Render(tb.Context(), source, look)
	if err != nil {
		tb.Fatal(err)
	}
	return doc
}
