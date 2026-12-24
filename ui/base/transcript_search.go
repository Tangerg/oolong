package base

import (
	"errors"
	"fmt"
	"image"
	"iter"
	"math"
	"slices"
)

// ErrStaleMatches reports matches of another transcript, revision or width.
var ErrStaleMatches = errors.New("base: search result does not match the transcript projection")

// ErrInvalidMatches reports matches that are out of order, outside the rows or without
// valid spans.
var ErrInvalidMatches = errors.New("base: invalid transcript search matches")

type transcriptSearch struct {
	source  transcriptLayoutKey
	matches []Match
	// At the middle of each sorted subrange, subtreeEnds holds the greatest end row in it.
	subtreeEnds []int
	current     int
}

// matchTarget is a match to scroll to. Its rows are valid only in source. In any other
// layout the text at its ends finds it.
type matchTarget struct {
	source      transcriptLayoutKey
	first, last int
	start, end  TextPoint
}

func (l TranscriptLayout) targetOf(m Match) matchTarget {
	target := matchTarget{source: l.key, first: m.Row, last: m.endRow() - 1}
	first, last := m.Spans[0], m.Spans[len(m.Spans)-1]
	start, _ := l.hit(Point{Row: target.first, Col: first.Col}, true)
	end, _ := l.hit(Point{Row: target.last, Col: last.Col + max(last.Width-1, 0)}, true)
	target.start, target.end = start.Start, end.Start
	return target
}

func (m matchTarget) rowsIn(layout TranscriptLayout) (first, last int, ok bool) {
	if layout.key == m.source {
		return m.first, m.last, true
	}
	start, found := layout.Caret(m.start)
	if !found {
		return 0, 0, false
	}
	end, _ := layout.Caret(m.end)
	return start.Row, max(start.Row, end.Row), true
}

// holdsMatch reports whether the view still has to show a match. A change of its text ends
// that.
func (t *Transcript) holdsMatch() bool {
	match, ok := t.scroll.standing().target.(matchTarget)
	return ok && t.shows(match.start.Content, match.start.Revision) && t.shows(match.end.Content, match.end.Revision)
}

func validateMatches(source TranscriptLayout, matches []Match) error {
	previousRow, end := source.StartRow(), source.EndRow()
	for i, match := range matches {
		if match.Row < previousRow || match.Row >= end {
			return fmt.Errorf("%w: match %d has an out-of-order or out-of-range row", ErrInvalidMatches, i)
		}
		if len(match.Spans) == 0 || len(match.Spans) > end-match.Row {
			return fmt.Errorf("%w: match %d has an empty or out-of-range row span", ErrInvalidMatches, i)
		}
		for j, span := range match.Spans {
			if span.Col < 0 || span.Width < 0 || span.Width > math.MaxInt-span.Col {
				return fmt.Errorf("%w: match %d span %d has an invalid cell range", ErrInvalidMatches, i, j)
			}
		}
		previousRow = match.Row
	}
	return nil
}

// newTranscriptSearch takes over matches. Only matches that contain others need
// subtreeEnds; without them the last match of a subrange has the greatest end.
func newTranscriptSearch(source TranscriptLayout, matches []Match) transcriptSearch {
	search := transcriptSearch{source: source.key, matches: matches, current: -1}
	for i := 1; i < len(matches); i++ {
		if matches[i-1].endRow() > matches[i].endRow() {
			search.subtreeEnds = make([]int, len(matches))
			search.index(0, len(matches))
			break
		}
	}
	return search
}

func (m Match) endRow() int { return m.Row + len(m.Spans) }

func (s *transcriptSearch) index(lo, hi int) int {
	if lo == hi {
		return 0
	}
	mid := lo + (hi-lo)/2
	m := s.matches[mid]
	end := max(m.endRow(), s.index(lo, mid), s.index(mid+1, hi))
	s.subtreeEnds[mid] = end
	return end
}

func cloneMatches(matches []Match) []Match {
	cloned := slices.Clone(matches)
	count := 0
	for _, m := range matches {
		count += len(m.Spans)
	}
	spans := make([]Span, count)
	for i, m := range matches {
		n := copy(spans, m.Spans)
		cloned[i].Spans = spans[:n:n]
		spans = spans[n:]
	}
	return cloned
}

// Matches returns a copy of the matches, or nil if they belong to an older layout.
func (t *Transcript) Matches() []Match {
	if t.search.source != t.Layout().key {
		return nil
	}
	return cloneMatches(t.search.matches)
}

// MatchesIn yields the matches that touch the rows [from, to), each with its index and one
// rectangle per row, which can be empty. It yields nothing if the matches belong to another
// layout. The iterator keeps the matches of the time of the call.
func (t *Transcript) MatchesIn(source TranscriptLayout, from, to int) iter.Seq2[int, image.Rectangle] {
	search := t.search
	return func(yield func(int, image.Rectangle) bool) {
		if search.source == source.key && from < to {
			search.visit(0, len(search.matches), from, to, yield)
		}
	}
}

func (s *transcriptSearch) visit(lo, hi, from, to int, yield func(int, image.Rectangle) bool) bool {
	if lo == hi || s.matches[lo].Row >= to {
		return true
	}
	mid := lo + (hi-lo)/2
	furthest := s.matches[hi-1].endRow()
	if s.subtreeEnds != nil {
		furthest = s.subtreeEnds[mid]
	}
	if furthest <= from {
		return true
	}
	if !s.visit(lo, mid, from, to, yield) {
		return false
	}
	match := s.matches[mid]
	end := min(to, match.endRow())
	for row := max(from, match.Row); row < end; row++ {
		span := match.Spans[row-match.Row]
		if !yield(mid, image.Rect(span.Col, row, span.Col+span.Width, row+1)) {
			return false
		}
	}
	return s.visit(mid+1, hi, from, to, yield)
}

// CurrentMatch returns the index of the current match, or -1.
func (t *Transcript) CurrentMatch(source TranscriptLayout) int {
	if t.search.source != source.key || len(t.search.matches) == 0 {
		return -1
	}
	return t.search.current
}

// MatchCount returns zero if the matches belong to another layout.
func (t *Transcript) MatchCount(source TranscriptLayout) int {
	if t.search.source != source.key {
		return 0
	}
	return len(t.search.matches)
}

// SetMatches replaces the matches of source. They must be ordered by Row, and each needs a
// span for every row it covers, within source and without negative values. Matches may
// overlap, and a span may be empty. On [ErrStaleMatches] and [ErrInvalidMatches] nothing
// has changed.
func (t *Transcript) SetMatches(source TranscriptLayout, matches []Match) error {
	t.assertMutable()
	if !t.acceptsMatches(source) {
		return ErrStaleMatches
	}
	if err := validateMatches(source, matches); err != nil {
		return err
	}
	t.installMatches(newTranscriptSearch(source, cloneMatches(matches)))
	return nil
}

func (t *Transcript) acceptsMatches(source TranscriptLayout) bool {
	return source.key.owner == t.namespace && source.key.revision == t.revision && source.key == t.Layout().key
}

func (t *Transcript) installMatches(search transcriptSearch) {
	t.search = search
	t.element.Invalidate()
}

// SelectMatch makes a match current without scrolling. It returns false for an index
// without a match.
func (t *Transcript) SelectMatch(index int) bool {
	return t.selectMatch(index, false)
}

// RevealMatch makes a match current and keeps it in view until the next scroll command,
// even when the width or another item changes. Content without text is kept in view only as
// long as its layout stays.
func (t *Transcript) RevealMatch(index int) bool {
	return t.selectMatch(index, true)
}

func (t *Transcript) selectMatch(index int, reveal bool) bool {
	t.assertMutable()
	source := t.Layout()
	if t.search.source != source.key || index < 0 || index >= len(t.search.matches) {
		return false
	}
	scrolled := reveal && t.scroll.hold(source.targetOf(t.search.matches[index]))
	if index != t.search.current || scrolled {
		t.search.current = index
		t.element.Invalidate()
	}
	return true
}
