package base

import (
	"errors"
	"image"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Point is a cell of a [TranscriptLayout]. Another layout can show something else there.
type Point struct{ Row, Col int }

// TextPoint is a place in the text of a block at one revision. It is not valid for any
// other text of the block, even if only the width has changed it.
type TextPoint struct {
	Content    BlockID
	Revision   uint64
	Position   text.Position
	identity   *byte // the transcript, because a BlockID is unique only there
	projection uint64
}

// Before compares the order in the transcript. It does not check the revisions.
func (p TextPoint) Before(q TextPoint) bool {
	if p.Content != q.Content {
		return p.Content < q.Content
	}
	return p.Position.Compare(q.Position) < 0
}

// TextRange excludes End.
type TextRange struct{ Start, End TextPoint }

// ErrStaleSelection reports that the selected text is gone or has changed.
var ErrStaleSelection = errors.New("base: selected content revision is unavailable")

// Selection is a range of text in a [Transcript]. It keeps places in the text, not cells,
// so a resize does not change it. A method that takes a position panics for an unknown
// affinity, and nothing has changed then.
type Selection struct {
	element         scene.Element
	clicks          Clicks
	clickProjection selectionClickProjection
	anchor, extent  TextPoint
	digest          uint64
	phase           selectionPhase
	// pressed is the cell where a drag began. If the pointer never leaves it, the release
	// selects nothing.
	pressed TextRange
	gesture TranscriptGesture
}

// selectionClickProjection ends a run of clicks when a reflow or a scroll has put other
// text under the pointer.
type selectionClickProjection struct {
	layout transcriptLayoutKey
	origin image.Point
}

type selectionPhase uint8

const (
	selectionNone selectionPhase = iota
	selectionHeld
	selectionDragging
)

// Begin starts a selection at p, which [Selection.Extend] continues. It panics for an
// unknown affinity.
func (s *Selection) Begin(p TextPoint) {
	requireMutable(s.element)
	if err := p.Position.Affinity.Validate(); err != nil {
		panic(err)
	}
	s.pressed = TextRange{}
	if s.setRange(TextRange{Start: p, End: p}, 0, true) {
		s.element.Invalidate()
	}
}

// Extend moves the end of the selection to p. It returns false, and changes nothing, if no
// drag is in progress or the selected text has changed. An unknown affinity always panics.
func (s *Selection) Extend(l TranscriptLayout, p TextPoint) bool {
	requireMutable(s.element)
	if err := p.Position.Affinity.Validate(); err != nil {
		panic(err)
	}
	if s.phase != selectionDragging {
		return false
	}
	if _, err := s.selected(l); err != nil {
		return false
	}
	return s.apply(l, TextRange{Start: s.anchor, End: p}, true)
}

func (s *Selection) Anchor() TextPoint { return s.anchor }

// release reports whether a drag was in progress. It keeps the run of clicks, so that a
// second press can select the word.
func (s *Selection) release() bool {
	requireMutable(s.element)
	if s.phase != selectionDragging {
		return false
	}
	if s.anchor == s.pressed.Start && s.extent == s.pressed.End {
		s.anchor, s.extent, s.phase = TextPoint{}, TextPoint{}, selectionNone
	} else {
		s.phase = selectionHeld
	}
	s.element.Invalidate()
	return true
}

// Done ends a drag and keeps the selection.
func (s *Selection) Done() {
	requireMutable(s.element)
	s.gesture = TranscriptGesture{}
	if s.endDrag() {
		s.element.Invalidate()
	}
}

func (s *Selection) endDrag() bool {
	if s.phase != selectionDragging {
		return false
	}
	s.phase = selectionHeld
	return true
}

func (s *Selection) press(mouse input.Mouse, source TranscriptLayout, at Point) (handled, changed bool) {
	projection := selectionClickProjection{layout: source.key, origin: mouse.Pos.Sub(image.Pt(at.Col, at.Row))}
	if s.clickProjection != projection {
		s.clicks.Reset()
		s.clickProjection = projection
	}
	switch s.clicks.Press(mouse) {
	case wordClicks:
		if word, ok := source.wordAt(at); ok {
			return true, s.setRange(word, 0, false)
		}
	case lineClicks:
		if line, ok := source.lineAt(at); ok {
			return true, s.setRange(line, 0, false)
		}
	}
	cell, ok := source.hit(at, true)
	if !ok {
		return false, s.endDrag()
	}
	s.pressed = cell
	return true, s.setRange(cell, 0, true)
}

func (s *Selection) cancel() {
	requireMutable(s.element)
	s.clicks.Reset()
	s.Done()
}

func (s *Selection) Clear() {
	if s.clear() {
		s.element.Invalidate()
	}
}

func (s *Selection) clear() bool {
	requireMutable(s.element)
	changed := s.phase != selectionNone || s.anchor != (TextPoint{}) || s.extent != (TextPoint{})
	s.anchor, s.extent = TextPoint{}, TextPoint{}
	s.phase = selectionNone
	s.gesture = TranscriptGesture{}
	s.clicks.Reset()
	return changed
}

// SetClickInterval sets the longest time between the clicks of a double or triple click.
// Zero or less uses [DefaultMultiClick].
func (s *Selection) SetClickInterval(interval time.Duration) {
	requireMutable(s.element)
	s.clicks.Within = interval
}

// Active reports whether there is a range, even an empty one.
func (s *Selection) Active() bool { return s.phase != selectionNone }

func (s *Selection) Dragging() bool { return s.phase == selectionDragging }

// Range returns the ends in text order. [Selection.Anchor] is where the selection began.
func (s *Selection) Range() (TextPoint, TextPoint) {
	if s.extent.Before(s.anchor) {
		return s.extent, s.anchor
	}
	return s.anchor, s.extent
}

// Set selects a range of l and ends a drag. It returns false if either end is not valid in
// l. An unknown affinity panics.
func (s *Selection) Set(l TranscriptLayout, selected TextRange) bool {
	requireMutable(s.element)
	for _, point := range [...]TextPoint{selected.Start, selected.End} {
		if err := point.Position.Affinity.Validate(); err != nil {
			panic(err)
		}
	}
	return s.apply(l, selected, false)
}

func (s *Selection) apply(l TranscriptLayout, selected TextRange, dragging bool) bool {
	start, end, digest, ok := l.resolveRange(selected)
	if !ok {
		return false
	}
	// Snapping to clusters can change which end comes first, so only Range sorts them.
	selected.Start.Position = start.normalize(selected.Start.Position)
	selected.End.Position = end.normalize(selected.End.Position)
	if s.setRange(selected, digest, dragging) {
		s.element.Invalidate()
	}
	return true
}

func (s *Selection) setRange(selected TextRange, digest uint64, dragging bool) bool {
	phase := selectionHeld
	if dragging {
		phase = selectionDragging
	}
	changed := s.phase != phase || s.anchor != selected.Start || s.extent != selected.End || s.digest != digest
	s.anchor, s.extent, s.digest, s.phase = selected.Start, selected.End, digest, phase
	return changed
}

// contentChanged clears a selection in a block with another revision, because nothing tells
// where its text went.
func (s *Selection) contentChanged(id BlockID, revision uint64) bool {
	requireMutable(s.element)

	if s.phase == selectionNone {
		return false
	}
	first, last := s.Range()
	if id >= first.Content && id <= last.Content && (id != first.Content || first.Revision != revision || id != last.Content || last.Revision != revision) {
		return s.clear()
	}
	return false
}

func (s *Selection) discardBefore(id BlockID) bool {
	requireMutable(s.element)

	if s.phase == selectionNone {
		return false
	}
	first, _ := s.Range()
	if first.Content < id {
		return s.clear()
	}
	return false
}

func (l TranscriptLayout) resolveRange(r TextRange) (start, end *transcriptTextMap, digest uint64, ok bool) {
	a, ok := l.resolve(r.Start)
	b, valid := l.resolve(r.End)
	if !ok || !valid {
		return nil, nil, 0, false
	}
	first, last := min(r.Start.Content, r.End.Content), max(r.Start.Content, r.End.Content)
	return a.mapping, b.mapping, l.interior(first, last), true
}

// selected returns the range in text order if l still shows the same text. It is empty
// without a selection.
func (s *Selection) selected(l TranscriptLayout) (TextRange, error) {
	if !s.Active() {
		return TextRange{}, nil
	}
	first, last := s.Range()
	span := TextRange{Start: first, End: last}
	if _, _, digest, ok := l.resolveRange(span); !ok || digest != s.digest {
		return TextRange{}, ErrStaleSelection
	}
	return span, nil
}

// Text returns the selected text as displayed, with soft-wrapped lines joined. It is not
// the source of a rendered document.
func (s *Selection) Text(l TranscriptLayout) (string, error) {
	span, err := s.selected(l)
	if err != nil || span.Start == span.End {
		return "", err
	}
	return joinPieces(l.pieces(span)), nil
}

// RectsIn returns the selected cells in the rows [from, to). If any of the selected text
// has changed, even outside these rows, it returns [ErrStaleSelection].
func (s *Selection) RectsIn(l TranscriptLayout, from, to int) ([]image.Rectangle, error) {
	span, err := s.selected(l)
	if err != nil || span.Start == span.End {
		return nil, err
	}
	from = max(from, l.StartRow())
	to = min(to, l.EndRow())
	if from >= to {
		return nil, nil
	}
	var out []image.Rectangle
	first, end := l.Visible(from, to-from)
	for id, block := range l.from(max(first, span.Start.Content)) {
		if id >= end || id > span.End.Content {
			break
		}
		if block.mapping != nil {
			out = block.appendRects(out, span.in(id, block.mapping), from, to)
		}
	}
	return out, nil
}

// DefaultMultiClick is the longest time between the clicks of a double or triple click.
const DefaultMultiClick = 400 * time.Millisecond

// multiClickSlack is how many cells the pointer may move between clicks.
const multiClickSlack = 1

const (
	wordClicks = 2
	lineClicks = 3
)

// Clicks counts presses in the same place, because a terminal reports only single ones. Two
// are a double click and three a triple click.
type Clicks struct {
	// Within is the longest time between two presses of a run. Zero or less uses
	// [DefaultMultiClick].
	Within time.Duration

	at    image.Point
	last  time.Time
	count int
}

// Press returns the number of this press in its run. A press elsewhere, too late or without
// a time starts a new run.
func (c *Clicks) Press(ev input.Mouse) int {
	return c.press(ev.Pos, ev.At)
}

func (c *Clicks) press(at image.Point, when time.Time) int {
	if when.IsZero() {
		c.at, c.last, c.count = at, when, 1
		return 1
	}
	within := c.Within
	if within <= 0 {
		within = DefaultMultiClick
	}
	near := coordinatesNear(at.X, c.at.X, multiClickSlack) &&
		coordinatesNear(at.Y, c.at.Y, multiClickSlack)
	elapsed := when.Sub(c.last)
	if c.count == 0 || !near || elapsed < 0 || elapsed > within {
		c.count = 1
	} else {
		c.count++
	}
	c.at, c.last = at, when
	return c.count
}

// Reset makes the next press the first of a run.
func (c *Clicks) Reset() {
	c.at, c.last, c.count = image.Point{}, time.Time{}, 0
}

func coordinatesNear(a, b, slack int) bool {
	if slack < 0 {
		return false
	}
	if a < b {
		a, b = b, a
	}
	return uint(a)-uint(b) <= uint(slack)
}
