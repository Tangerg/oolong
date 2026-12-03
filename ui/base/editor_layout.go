package base

import "github.com/Tangerg/oolong/ui/core/text"

// A single-line view has one visual row at every width. Edits and policy changes
// discard the cached projection before revealing the caret.
func (e *Editor) layoutFor(width int) *text.Layout {
	width = max(width, 0)
	if e.oneLine() {
		width = 0
	}
	if e.layout != nil && e.layout.Width() == width {
		return e.layout
	}
	lines := e.document().lines
	content := make([]text.Line, max(1, len(lines)))
	for i, line := range lines {
		content[i] = text.Line{{Text: line}}
	}
	e.layout = text.NewLayout(text.LayoutConfig{Lines: content, Width: width, ReserveCaret: true})
	return e.layout
}
