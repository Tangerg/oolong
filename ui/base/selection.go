package base

import (
	"errors"
	"image"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Point is a transient cell in a transcript layout, never selection ownership.
type Point struct{ Row, Col int }

// TextPoint addresses a grapheme boundary in one retained content revision.
// The private projection identity detects a renderer whose text projection changes
// meaning when its width changes; an old selection is refused, never reinterpreted.
type TextPoint struct {
	Content    BlockID
	Revision   uint64
	Position   text.Position
	identity   *byte // non-retaining identity: a BlockID is local to its transcript
	projection uint64
}

// Before compares logical positions in transcript order; it does not validate revision availability.
func (p TextPoint) Before(q TextPoint) bool {
	if p.Content != q.Content {
		return p.Content < q.Content
	}
	return p.Position.Compare(q.Position) < 0
}

// TextRange uses half-open logical endpoints; layout projection never rewrites its anchor.
type TextRange struct{ Start, End TextPoint }

// ErrStaleSelection reports that selected content or its logical text projection is no longer available.
var ErrStaleSelection = errors.New("base: selected content revision is unavailable")

// Selection owns logical anchors. Width, scroll and cell rectangles are read-only
// projections, so a resize cannot silently select a different word.
// Unknown position affinities panic before changing the anchors or gesture.
type Selection struct {
	element         scene.Element
	clicks          Clicks
	clickProjection selectionClickProjection
	anchor, extent  TextPoint
	digest          uint64
	phase           selectionPhase
	// pressed is the cell a pointer drag began on. A release that never left it
	// was a click, which selects nothing.
	pressed TextRange
	gesture TranscriptGesture
}

// A repaint preserves a click run; reflow or scrolling can give the same screen
// coordinates another meaning even when the content revision stays unchanged.
type selectionClickProjection struct {
	layout transcriptLayoutKey
	origin image.Point
}

// selectionPhase is where the selection stands; only a selected range can be
// dragged, so a drag without one is not representable.
type selectionPhase uint8

const (
	selectionNone     selectionPhase = iota
	selectionHeld                    // a range is selected
	selectionDragging                // a range is selected and a drag is extending it
)

// Begin starts a directional selection anchored to one content revision.
// It panics for an unknown affinity or during a read-only projection, before changing the selection.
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

// Extend moves the active endpoint in l. It returns false if the gesture or its
// selected content is no longer available. An unknown affinity panics even
// without an active drag. A refusal preserves the previous range.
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

// release ends a pointer drag and reports whether one was in progress. A drag that
// never left the cell it began on was a click, so it leaves nothing selected rather
// than that one cell; the click run survives, so a second press can still select
// the word.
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

// Done ends dragging while retaining the selected logical range.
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

// cancel ends the gesture together with its click run.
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

// SetClickInterval configures the gap between presses in one selection gesture.
// Nonpositive values use DefaultMultiClick. It panics during a read-only projection.
func (s *Selection) SetClickInterval(interval time.Duration) {
	requireMutable(s.element)
	s.clicks.Within = interval
}

// Active reports whether a logical range is selected, including an empty range.
func (s *Selection) Active() bool { return s.phase != selectionNone }

func (s *Selection) Dragging() bool { return s.phase == selectionDragging }

// Range returns endpoints in reading order without changing the directional anchor.
func (s *Selection) Range() (TextPoint, TextPoint) {
	if s.extent.Before(s.anchor) {
		return s.extent, s.anchor
	}
	return s.anchor, s.extent
}

// Set selects the range as it reads in l and settles any active drag. It returns
// false if either endpoint is unavailable. An unknown affinity or a read-only
// scene panics before the selection changes.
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
	// Interior bytes can snap past one another. Store aligned endpoints
	// in drag order and let Range order them once for every reader.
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

// contentChanged clears a range touching replaced semantic content. There is
// no guessed byte adjustment across arbitrary renderer revisions. Only the
// transcript that owns the content identities retires them.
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

// discardBefore clears a selection that touches retired content identities.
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

// selected is the ordered range as l still shows it. An inactive or empty
// selection has equal endpoints.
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

// Text copies safe logical text from the supplied projection, joining soft wraps without inventing source syntax.
func (s *Selection) Text(l TranscriptLayout) (string, error) {
	span, err := s.selected(l)
	if err != nil || span.Start == span.End {
		return "", err
	}
	return joinPieces(l.pieces(span)), nil
}

// RectsIn returns selected cells in the half-open absolute row window [from, to).
// It checks the entire selection even when the changed text lies outside the window.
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

// DefaultMultiClick is how close together two presses have to be to count as one
// gesture. It is what desktop systems have settled on.
const DefaultMultiClick = 400 * time.Millisecond

// multiClickSlack is how far the pointer may move between presses of one gesture. A
// cell, because a hand on a trackpad does not hold a pixel and a gesture that broke
// because the pointer drifted one column would feel like the double-click had failed.
const multiClickSlack = 1

// The presses of one run that select a word and a line instead of a point.
const (
	wordClicks = 2
	lineClicks = 3
)

// Clicks counts a run of presses in the same place as one gesture: one for a single
// click, two for a double, three for a triple.
//
// A terminal reports two presses and not a double-click, so whether they are one
// gesture is a question about when they arrived. The time is an argument rather than
// read here: a type that called time.Now could not be told to be at a particular
// moment.
type Clicks struct {
	// Within is how close together presses must be. Zero uses [DefaultMultiClick].
	Within time.Duration

	at    image.Point
	last  time.Time
	count int
}

// Press records a press and reports which of the run it is.
//
// A press far from the last one, or long after it, starts a new run — and so does the
// first press of all, because the zero value has never seen one, and so does one that
// arrived with no time on it, because there is nothing to compare.
//
// The time comes from the event rather than from a clock here, because arrival is a
// fact about the input and the thing that read it is the only thing that knows.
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

// Reset forgets the run, which a caller does when something else has happened that
// makes the next press a first one.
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
