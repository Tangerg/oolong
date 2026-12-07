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
	lines := e.Session().lines
	if len(lines) == 0 {
		lines = emptyDocument
	}
	switch {
	case e.layout == nil || e.layout.Width() != width:
		e.layout = text.NewLayout(text.LayoutConfig{Lines: editorLines(lines), Width: width, ReserveCaret: true})
	case !samePublication(e.laidOut, lines):
		first, count, replacement := changedLines(e.laidOut, lines)
		e.layout = e.layout.Splice(first, count, editorLines(replacement), 0)
	}
	e.laidOut = lines
	return e.layout
}

// samePublication reports whether two published line slices are one publication,
// which is cheaper than comparing their contents and exact because neither changes.
func samePublication(a, b []string) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// changedLines is the run of was, from first for count lines, that now reads as
// replacement: everything outside it is unchanged. Unchanged lines share their
// strings with the earlier publication, so most comparisons end at the pointer.
func changedLines(was, now []string) (first, count int, replacement []string) {
	limit := min(len(was), len(now))
	for first < limit && was[first] == now[first] {
		first++
	}
	common := 0
	for common < limit-first && was[len(was)-1-common] == now[len(now)-1-common] {
		common++
	}
	return first, len(was) - first - common, now[first : len(now)-common]
}

// emptyDocument is how an unwritten session lays out: one empty line, which is
// what the caret needs, published once so that it compares as unchanged.
var emptyDocument = []string{""}

func editorLines(lines []string) []text.Line {
	content := make([]text.Line, len(lines))
	for i, line := range lines {
		content[i] = text.Line{{Text: line}}
	}
	return content
}
