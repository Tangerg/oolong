package base

import (
	"errors"
	"fmt"
	"image"
	"iter"
	"math"
	"slices"
)

// ErrStaleMatches rejects physical matches from a different transcript, content revision or width.
var ErrStaleMatches = errors.New("base: search result does not match the transcript projection")

// ErrInvalidMatches rejects unordered matches, out-of-range row spans and invalid cell ranges.
var ErrInvalidMatches = errors.New("base: invalid transcript search matches")

type transcriptSearch struct {
	source  transcriptLayoutKey
	matches []Match
	// At the midpoint of each sorted subtree, its greatest exclusive end row.
	subtreeEnds []int
	current     int
	reveal      *matchReveal
}

// Physical spans expire on reflow. Only the scroll command that revealed
// this occurrence may keep its logical endpoints visible in a new viewport.
type matchReveal struct {
	version    *byte
	start, end TextPoint
}

func (m Match) startPoint(layout TranscriptLayout) TextPoint {
	first := m.Spans[0]
	hit, _ := layout.hit(Point{Row: m.Row, Col: first.Col}, first.Width == 0)
	return hit.Start
}

func (t *Transcript) revealingMatch() bool {
	return t.search.reveal != nil && t.search.reveal.version == t.scroll.version
}

func (t *Transcript) matchRows(layout TranscriptLayout) (first, last int, ok bool) {
	if !t.revealingMatch() {
		return 0, 0, false
	}
	if layout.key == t.search.source {
		m := t.search.matches[t.search.current]
		first = m.Row - layout.StartRow()
		return first, first + len(m.Spans) - 1, true
	}
	start, valid := layout.Caret(t.search.reveal.start)
	if !valid {
		return 0, 0, false
	}
	end, _ := layout.Caret(t.search.reveal.end)
	return start.Row - layout.StartRow(), max(start.Row, end.Row) - layout.StartRow(), true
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

// Ordered ends make the final match of any subrange its upper bound.
// Only nested matches need a separate index of subtree ends. The caller
// transfers ownership of the matches and their spans.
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

// Matches returns a detached copy of the current search projection.
func (t *Transcript) Matches() []Match {
	if t.search.source != t.Layout().key {
		return nil
	}
	return cloneMatches(t.search.matches)
}

// MatchesIn yields accepted result indices and their absolute cell rectangles
// for rows in [from, to), in result order. Each intersecting row has one
// rectangle, possibly zero-width. The iterator keeps the search snapshot at
// call time. A different source projection yields nothing.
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

// CurrentMatch returns the selected match index, or -1 when no match is current.
func (t *Transcript) CurrentMatch(source TranscriptLayout) int {
	if t.search.source != source.key || len(t.search.matches) == 0 {
		return -1
	}
	return t.search.current
}

// MatchCount returns the number of accepted matches for this projection.
func (t *Transcript) MatchCount(source TranscriptLayout) int {
	if t.search.source != source.key {
		return 0
	}
	return len(t.search.matches)
}

// SetMatches accepts detached physical matches in nondecreasing row order, with
// at least one span per match inside source's row space and nonnegative cell
// ranges. Overlapping matches and zero-width spans are valid. A foreign or stale
// source returns ErrStaleMatches; malformed matches return ErrInvalidMatches.
// Cell ranges may extend beyond the viewport and are clipped during drawing.
// Rejection leaves the previously accepted search state unchanged.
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

// SelectMatch marks a match as current while leaving the reader's scroll position alone.
func (t *Transcript) SelectMatch(index int) bool {
	return t.selectMatch(index, false)
}

// RevealMatch selects a valid match and keeps its rows in view through resize
// until another scroll command or selection. Reflow requires equivalent text.
func (t *Transcript) RevealMatch(index int) bool {
	return t.selectMatch(index, true)
}

func (t *Transcript) selectMatch(index int, reveal bool) bool {
	t.assertMutable()
	source := t.Layout()
	if t.search.source != source.key || index < 0 || index >= len(t.search.matches) {
		return false
	}
	var scrolled bool
	t.search.reveal = nil
	if reveal {
		match := t.search.matches[index]
		first := match.Row - source.StartRow()
		scrolled = t.scroll.requestReveal(first, first+(len(match.Spans)-1))
		last := match.Spans[len(match.Spans)-1]
		cell := Point{Row: match.Row + len(match.Spans) - 1, Col: last.Col + max(last.Width-1, 0)}
		end, _ := source.hit(cell, last.Width == 0)
		t.search.reveal = &matchReveal{version: t.scroll.version, start: match.startPoint(source), end: end.Start}
	}
	if index != t.search.current || scrolled {
		t.search.current = index
		t.element.Invalidate()
	}
	return true
}
