package base

import "github.com/Tangerg/oolong/ui/core/text"

// A single-line view has one visual row at every width. An edit re-wraps only the
// lines it changed; a policy change discards the cached projection before
// revealing the caret.
func (e *Editor) layoutFor(width int) *text.Layout {
	width = max(width, 0)
	if e.oneLine() {
		width = 0
	}
	if e.layout == nil || e.layout.Width() != width {
		s := e.Session()
		e.layout = text.NewLayout(text.LayoutConfig{
			Lines: editorLines(s.lines), Width: width, ReserveCaret: true, Revision: s.Revision(),
		})
	}
	return e.layout
}

func editorLines(lines []string) []text.Line {
	// The zero session has one insertion point before it owns any text.
	content := make([]text.Line, max(1, len(lines)))
	for i, line := range lines {
		content[i] = text.Line{{Text: line}}
	}
	return content
}
