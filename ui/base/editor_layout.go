package base

import "github.com/Tangerg/oolong/ui/core/text"

// layoutFor uses one layout for every width of a single line, which never wraps.
func (e *Editor) layoutFor(width int) *text.Layout {
	width = max(width, 0)
	if e.oneLine() {
		width = 0
	}
	if e.layout == nil || e.layout.Width() != width {
		s := e.session
		e.layout = text.NewLayout(text.LayoutConfig{
			Lines: editorLines(s.lines), Width: width, ReserveCaret: true, Revision: s.Revision(),
		})
	}
	return e.layout
}

func editorLines(lines []string) []text.Line {
	content := make([]text.Line, len(lines))
	for i, line := range lines {
		content[i] = text.Line{{Text: line}}
	}
	return content
}
