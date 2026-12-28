package text

import (
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/internal/grapheme"
	"github.com/Tangerg/oolong/ui/core/layout"
)

// Truncate cuts the line to width columns. Only a line that is cut gets the ellipsis, as
// [Line.WithSuffix] adds it.
func (l Line) Truncate(width int, ellipsis string) Line {
	if width <= 0 {
		return nil
	}
	used := 0
	for u := range l.eachUnit() {
		used = layout.Sum(used, u.width)
		if used > width {
			return l.WithSuffix(width, ellipsis)
		}
	}
	return l.Display()
}

// Preview wraps the line to at most height rows. The last one gets suffix if any row is
// hidden.
func (l Line) Preview(width, height int, suffix string) []Line {
	if width <= 0 || height <= 0 {
		return nil
	}
	rows, hidden := l.WrapLimit(width, height)
	shown := make([]Line, len(rows))
	for i := range shown {
		shown[i] = rows[i].Line
	}
	if hidden {
		shown[height-1] = shown[height-1].WithSuffix(width, suffix)
	}
	return shown
}

// WithSuffix appends suffix and shortens the line until both fit in width columns. The line is
// cut at a cluster boundary, and suffix never joins what is before it.
//
// suffix takes the style of the last cluster that is kept and never a link. If it is too wide
// itself, it is cut and stands alone. Tabs become spaces, and what a terminal does not show is
// left out. A width that is not positive returns nothing.
func (l Line) WithSuffix(width int, suffix string) Line {
	if width <= 0 {
		return nil
	}
	ending := newSuffix(suffix, width)
	b := borrowUnits()
	defer b.release()
	used := 0
	for u := range l.eachUnit() {
		next := layout.Sum(used, u.width)
		if ending.endColumn(next) > width {
			break
		}
		b.units = append(b.units, u)
		used = next
	}
	// Only the last cluster can join what follows, and only the next rune decides that.
	kept := b.units
	for len(kept) > 0 && Joins(kept[len(kept)-1].cluster, ending.firstRune) {
		kept = kept[:len(kept)-1]
	}
	out := newLine(kept)
	if ending.value == "" {
		return out
	}
	style := grid.Style{}
	if n := len(kept); n > 0 {
		style = kept[n-1].style()
	}
	if n := len(out); n > 0 && out[n-1].Style == style && out[n-1].Link == "" {
		out[n-1].Text += ending.value
		return out
	}
	return append(out, Span{Text: ending.value, Style: style})
}

type suffix struct {
	value, firstRune     string
	headWidth, tailWidth int
	hasTab               bool
}

func newSuffix(value string, width int) suffix {
	value = prefix(Of(value, grid.Style{}).Display().String(), width)
	_, size := utf8.DecodeRuneInString(value)
	head, tail, hasTab := strings.Cut(value, "\t")
	return suffix{
		value: value, firstRune: value[:size],
		headWidth: Width(head), tailWidth: Width(tail), hasTab: hasTab,
	}
}

func (s suffix) endColumn(column int) int {
	end := layout.Sum(column, s.headWidth)
	if s.hasTab {
		// After its first tab, suffix no longer depends on the column it began at.
		end = layout.Sum(advanceCluster("\t", end), s.tailWidth)
	}
	return end
}

func prefix(s string, budget int) string {
	col, end := 0, 0
	clusters := grapheme.New(s)
	for clusters.Next() {
		next := advanceCluster(clusters.Value(), col)
		if next > budget {
			break
		}
		col = next
		end = clusters.End()
	}
	return s[:end]
}
