package text

import (
	"iter"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/internal/grapheme"
)

// Dropping a control can join two clusters. The text is therefore cut into clusters after
// that, and the runs keep the original bytes for styles and selection.
type displayProjection struct {
	source string
	text   string
	runs   []sourceRun
}

type sourceRun struct {
	displayStart, sourceStart int
}

// Cluster is one cluster on display and the bytes of the source it stands for, which can
// include some that are not shown.
type Cluster struct {
	Text     string
	From, To int
}

func (l Line) sections() iter.Seq2[int, Line] {
	return func(yield func(int, Line) bool) {
		offset := 0
		for start := 0; start < len(l); {
			end := l.sectionEnd(start)
			section := l[start:end]
			if !yield(offset, section) {
				return
			}
			offset += section.ByteLen()
			start = end
		}
	}
}

func (l Line) sectionEnd(start int) int {
	end := start + 1
	for end < len(l) && !l[end].BreakBefore {
		end++
	}
	return end
}

func projectDisplay(source string) displayProjection {
	p := displayProjection{source: source, text: source}
	if displayable(source) {
		return p
	}
	var value strings.Builder
	value.Grow(len(source))
	var filter displayFilter
	from := 0
	for at, cluster := range Clusters(source) {
		if !filter.hides(cluster) {
			continue
		}
		if from < at {
			p.runs = append(p.runs, sourceRun{displayStart: value.Len(), sourceStart: from})
			value.WriteString(source[from:at])
		}
		from = at + len(cluster)
	}
	if from < len(source) {
		p.runs = append(p.runs, sourceRun{displayStart: value.Len(), sourceStart: from})
		value.WriteString(source[from:])
	}
	p.text = value.String()
	return p
}

// clusters also yields where each cluster starts in the display text.
func (p displayProjection) clusters() iter.Seq2[int, Cluster] {
	return func(yield func(int, Cluster) bool) {
		run := 0
		sourceByte := func(at int) int {
			if len(p.runs) == 0 {
				return at
			}
			for run+1 < len(p.runs) && p.runs[run+1].displayStart <= at {
				run++
			}
			return p.runs[run].sourceStart + at - p.runs[run].displayStart
		}
		clusters := grapheme.New(p.text)
		for clusters.Next() {
			cluster := Cluster{
				Text: clusters.Value(),
				From: sourceByte(clusters.Start()),
				To:   sourceByte(clusters.End()-1) + 1,
			}
			if !yield(clusters.Start(), cluster) {
				return
			}
		}
	}
}

func (p displayProjection) containsSourceByte(at int) bool {
	if at < 0 || at >= len(p.source) {
		return false
	}
	if len(p.runs) == 0 {
		return p.text != ""
	}
	index := sort.Search(len(p.runs), func(i int) bool { return p.runs[i].sourceStart > at }) - 1
	if index < 0 {
		return false
	}
	end := len(p.text)
	if index+1 < len(p.runs) {
		end = p.runs[index+1].displayStart
	}
	return at-p.runs[index].sourceStart < end-p.runs[index].displayStart
}

func (p displayProjection) match(cluster Cluster, offsets []int) (bool, []int) {
	matched := false
	for len(offsets) > 0 && offsets[0] < cluster.To {
		if offsets[0] >= cluster.From && p.containsSourceByte(offsets[0]) {
			matched = true
		}
		offsets = offsets[1:]
	}
	return matched, offsets
}

func (l Line) clusters() iter.Seq2[Cluster, *Span] {
	return func(yield func(Cluster, *Span) bool) {
		if len(l) == 1 {
			sectionClusters(l)(yield)
			return
		}
		for offset, section := range l.sections() {
			for cluster, span := range sectionClusters(section) {
				cluster.From += offset
				cluster.To += offset
				if !yield(cluster, span) {
					return
				}
			}
		}
	}
}

// sectionClusters also yields the span each cluster starts in.
func sectionClusters(section Line) iter.Seq2[Cluster, *Span] {
	return func(yield func(Cluster, *Span) bool) {
		if len(section) == 1 {
			spanClusters(&section[0], yield)
			return
		}
		if separable(section) {
			runeClusters(section, yield)
			return
		}
		for cluster, span := range styledClusters(section, projectDisplay(section.String())) {
			if !yield(cluster, span) {
				return
			}
		}
	}
}

// A reader may need only the first rows of a long span. One cluster stays pending, because
// after a dropped control it can still join the next.
func spanClusters(span *Span, yield func(Cluster, *Span) bool) {
	s := span.Text
	g := grapheme.New(s)
	from := 0
	for g.Next() {
		if !displayable(g.Value()) {
			for _, c := range projectDisplay(s[from:]).clusters() {
				c.From += from
				c.To += from
				if !yield(c, span) {
					return
				}
			}
			return
		}
		if end := g.Start(); end > 0 {
			if !yield(Cluster{Text: s[from:end], From: from, To: end}, span) {
				return
			}
			from = end
		}
	}
	if from < len(s) {
		yield(Cluster{Text: s[from:], From: from, To: len(s)}, span)
	}
}

func runeClusters(section Line, yield func(Cluster, *Span) bool) {
	offset := 0
	for i := range section {
		span := &section[i]
		for at := 0; at < len(span.Text); {
			size := 1
			if span.Text[at] >= utf8.RuneSelf {
				_, size = utf8.DecodeRuneInString(span.Text[at:])
			}
			if !yield(Cluster{Text: span.Text[at : at+size], From: offset + at, To: offset + at + size}, span) {
				return
			}
			at += size
		}
		offset += len(span.Text)
	}
}

func styledClusters(line Line, display displayProjection) iter.Seq2[Cluster, *Span] {
	return func(yield func(Cluster, *Span) bool) {
		appearance := spanCursor{spans: line, end: len(line[0].Text)}
		for _, cluster := range display.clusters() {
			if !yield(cluster, appearance.at(cluster.From)) {
				return
			}
		}
	}
}

type spanCursor struct {
	spans      Line
	index, end int
}

func (c *spanCursor) at(sourceByte int) *Span {
	for c.index+1 < len(c.spans) && sourceByte >= c.end {
		c.index++
		c.end += len(c.spans[c.index].Text)
	}
	return &c.spans[c.index]
}
