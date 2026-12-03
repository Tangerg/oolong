package markdown

import (
	"testing"
)

func mustRender(tb testing.TB, source string, look Look) *Snapshot {
	tb.Helper()
	doc, err := Render(tb.Context(), source, look)
	if err != nil {
		tb.Fatal(err)
	}
	return doc
}
