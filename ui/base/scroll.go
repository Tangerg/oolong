package base

import (
	"context"
	"math"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

const ActionScroll scene.ActionID = "scroll"

// ScrollRequest uses signed row deltas so callers do not depend on key bindings
// or viewport size. Positive rows move toward the end.
type ScrollRequest struct{ Rows int }

func (s *Scroll) action(label string, availability func(ScrollRequest) scene.Availability) scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[ScrollRequest, int]{
		ID: ActionScroll, Label: label, Availability: availability,
		Run: func(_ context.Context, request ScrollRequest) (scene.ActionResult[int], error) {
			before := s.intent
			s.By(request.Rows)
			state := scene.AppliedIf(s.intent != before)
			return scene.ActionResult[int]{State: state, Value: s.Offset()}, nil
		},
	}).Binding()
}

// Scroll owns where a reader is in content taller than its window, and whether the
// window follows appended rows. A reader who scrolls up keeps the same content in view
// as more rows arrive. The zero value shows the start. [Scroll.ToBottom] enables
// following. A Scroll must not be copied after first use.
type Scroll struct {
	element scene.Element
	// place finds a target that only the content can locate, in the layout its reader
	// last saw. Content that addresses nothing but rows leaves it nil.
	place func(target any, from scrollGeometry) scrollGeometry

	// intent is the last command. Frames settle it and never write it.
	intent       *scrollIntent
	presentation scene.Snapshot[scrollProjection]
	// wheel turns the terminal's reports into rows, keeping the part of a row a
	// report was worth but did not fill.
	wheel input.WheelAccumulator
}

// scrollIntent is immutable. Every command installs a new one, so an admitted frame
// that names it has shown exactly that request.
type scrollIntent struct {
	// from is where the reader was. A target is placed from here in every layout, so
	// an old window cannot over-scroll a larger new one.
	from      scrollGeometry
	following bool
	// target is what the reader asked to see, in the content's own coordinates. Rows
	// exist only in a layout: a resize or a revision before the next frame moves them.
	// Its dynamic type is comparable.
	target any
	// held keeps a shown target in view until the next command.
	held bool
}

// scrollRows is a target that names rows, counted from the start of the content.
type scrollRows struct{ first, last int }

// cursorTarget is the content's own cursor, wherever it is when a frame shows it.
type cursorTarget struct{}

// Offset is the current scroll position. Input may change it before another frame
// commits; use [List.Hit] or [Filter.Hit] to query rows in the presented frame.
func (s *Scroll) Offset() int { return s.resolved().offset }

func (s *Scroll) FollowingEnd() bool { return s.intent != nil && s.intent.following }

// By scrolls a number of rows: negative towards the start, positive towards the end.
//
// Reaching the end starts following again, which is what every log viewer does and
// what a reader means by scrolling to the bottom.
func (s *Scroll) By(rows int) {
	s.publish(s.change(func(now scrollIntent) scrollIntent {
		if rows == 0 {
			return now
		}
		at := s.locate(now.target, now.from)
		at.offset = saturatingMove(at.offset, rows, at.max())
		return scrollIntent{from: at, following: at.offset == at.max()}
	}))
}

func (s *Scroll) ToBottom() {
	s.publish(s.change(func(now scrollIntent) scrollIntent {
		now.from.offset = now.from.max()
		return scrollIntent{from: now.from, following: true}
	}))
}

func (s *Scroll) ToTop() { s.publish(s.toTop()) }

func (s *Scroll) toTop() bool {
	return s.change(func(now scrollIntent) scrollIntent {
		now.from.offset = 0
		return scrollIntent{from: now.from}
	})
}

// Discard removes rows from the start of the content while preserving the row under
// the reader when it still exists.
//
// A streaming transcript uses this after publishing a prefix. A following window
// stays at the new end; a reader above the new start lands on the first retained row.
func (s *Scroll) Discard(rows int) { s.publish(s.discard(rows)) }

func (s *Scroll) discard(rows int) bool {
	return s.change(func(now scrollIntent) scrollIntent {
		now.from.discard(rows)
		if now.following {
			now.from.offset = now.from.max()
		}
		if span, ok := now.target.(scrollRows); ok {
			now.target = scrollRows{first: layout.Remaining(span.first, rows), last: layout.Remaining(span.last, rows)}
		}
		return now
	})
}

// Reveal stops following and makes as much of the inclusive range [first, last]
// visible as fits, with minimal scrolling. A range taller than the window aligns
// at its start. The next complete frame resolves the request against its actual
// size, including after a resize or before first layout. Manual scrolling starts
// from the revealed rows, and a later request replaces one no frame has shown.
func (s *Scroll) Reveal(first, last int) {
	s.publish(s.show(scrollRows{first: min(first, last), last: max(first, last)}))
}

// show asks for target once, in place of anything asked for before.
func (s *Scroll) show(target any) bool {
	return s.change(func(now scrollIntent) scrollIntent { return scrollIntent{from: now.from, target: target} })
}

// hold asks for target and keeps it in view through later frames.
func (s *Scroll) hold(target any) bool {
	return s.change(func(now scrollIntent) scrollIntent {
		return scrollIntent{from: now.from, target: target, held: true}
	})
}

// HalfPages scrolls by half the admitted viewport for each step.
func (s *Scroll) HalfPages(n int) { s.By(scrollPages(n, s.standing().from.window/2)) }

// Pages scrolls whole windows, keeping one row of overlap so the reader has
// something to recognise on the other side of the jump.
func (s *Scroll) Pages(n int) { s.By(scrollPages(n, s.standing().from.window-1)) }

// HandleWheel consumes vertical wheel reports, each worth what its
// [input.Mouse.Wheel] says. Other mouse actions pass through to the caller.
func (s *Scroll) HandleWheel(mouse input.Mouse) bool {
	requireMutable(s.element)
	if mouse.Action != input.WheelUp && mouse.Action != input.WheelDown {
		return false
	}
	s.By(s.wheel.Accumulate(mouse))
	return true
}

func (s *Scroll) Do(action keymap.Action) bool {
	switch action {
	case ScrollUp:
		s.By(-1)
	case ScrollDown:
		s.By(1)
	case ScrollPageUp:
		s.Pages(-1)
	case ScrollPageDown:
		s.Pages(1)
	case ScrollTop:
		s.ToTop()
	case ScrollBottom:
		s.ToBottom()
	default:
		return false
	}
	return true
}

// Stage returns the layout to draw for this frame. Its bounds and offset become
// visible to input when the complete [scene.Root] frame commits. Stage a Scroll
// once per frame and use [ScrollLayout.Reveal] to refine it.
// Stage panics during read-only projection or outside the attached owner's scene.
// A Scroll without an Element follows the supplied frame's lifetime.
func (s *Scroll) Stage(frame scene.Frame, total, window int) ScrollLayout {
	return s.stage(frame, total, window, s.locate)
}

// stage places a target with the content's candidate layout, which its reader has not
// seen yet.
func (s *Scroll) stage(frame scene.Frame, total, window int, place func(any, scrollGeometry) scrollGeometry) ScrollLayout {
	if !s.element.IsZero() {
		requireProjection(s.element, frame)
	}
	candidate := s.candidate(total, window, place)
	staged := s.presentation.Stage(frame, scrollProjection{geometry: candidate.geometry(), intent: s.intent})
	return ScrollLayout{staged: staged, candidate: candidate}
}

// Resolve is the pure layout projection used when a scene group positions content.
func (s *Scroll) Resolve(total, window int) int {
	return s.candidate(total, window, s.locate).geometry().offset
}

func (s *Scroll) candidate(total, window int, place func(any, scrollGeometry) scrollGeometry) scrollCandidate {
	now := s.standing()
	return scrollCandidate{
		origin: now.from.offset, total: total, window: window,
		following: now.following, target: now.target, place: place,
	}
}

// standing is the last command as the latest admitted frame left it. The next input
// and the next paint both start here: at that frame's geometry, no longer owing a
// target it showed.
func (s *Scroll) standing() scrollIntent {
	var now scrollIntent
	if s.intent != nil {
		now = *s.intent
	}
	if shown := s.presentation.Value(); shown.intent == s.intent {
		now.from = shown.geometry
		if shown.geometry.window > 0 && !now.held {
			now.target = nil
		}
	}
	return now
}

func (s *Scroll) resolved() scrollGeometry {
	now := s.standing()
	return s.locate(now.target, now.from)
}

func (s *Scroll) locate(target any, from scrollGeometry) scrollGeometry {
	switch {
	case target == nil:
		return from
	case s.place == nil:
		return placeRows(target, from)
	default:
		return s.place(target, from)
	}
}

// placeRows leaves the reader alone for a target only the content could locate.
func placeRows(target any, from scrollGeometry) scrollGeometry {
	if rows, ok := target.(scrollRows); ok {
		from.revealRange(rows.first, rows.last)
	}
	return from
}

// change installs what command makes of the standing intent, reporting whether that
// asks for anything new.
func (s *Scroll) change(command func(now scrollIntent) scrollIntent) bool {
	requireMutable(s.element)
	now := s.standing()
	next := command(now)
	if next == now {
		return false
	}
	installed := next // Repeating a command allocates nothing.
	s.intent = &installed
	return true
}

func (s *Scroll) publish(changed bool) {
	if changed {
		s.element.Invalidate()
	}
}

type scrollProjection struct {
	geometry scrollGeometry
	intent   *scrollIntent
}

// A scrollCandidate keeps the facts that decide one frame's window, so refining them
// gives the same window in any order.
type scrollCandidate struct {
	origin        int // Before this frame's extents clamp it.
	total, window int
	following     bool
	target        any
	place         func(any, scrollGeometry) scrollGeometry
}

func (c scrollCandidate) geometry() scrollGeometry {
	geometry := scrollGeometry{offset: c.origin}
	geometry.layout(c.total, c.window)
	if c.following {
		geometry.offset = geometry.max()
	}
	if c.target != nil {
		geometry = c.place(c.target, geometry)
	}
	return geometry
}

// ScrollLayout borrows the sole staged scroll projection during its producing paint
// callback. It must not be copied after first use. Its operations panic after Prepare
// returns; read Scroll.Offset for the current controller position.
type ScrollLayout struct {
	_         identity.NoCopy
	staged    *scene.Staged[scrollProjection]
	candidate scrollCandidate
}

// Offset returns the offset of this in-progress candidate layout.
// It panics after the frame's preparation borrow has expired.
func (l *ScrollLayout) Offset() int {
	if l.staged == nil {
		return 0
	}
	return l.staged.Value().geometry.offset
}

// Reveal refines this candidate to include the requested rows without changing scroll intent.
// It panics after Prepare returns or during the frame owner's read-only projection.
func (l *ScrollLayout) Reveal(first, last int) {
	next := l.candidate
	next.target, next.place = scrollRows{first: min(first, last), last: max(first, last)}, placeRows
	l.refine(next)
}

// Resize refines the candidate viewport, retaining its original offset before provisional clamping.
// It panics after Prepare returns or during the frame owner's read-only projection.
func (l *ScrollLayout) Resize(window int) {
	next := l.candidate
	next.window = window
	l.refine(next)
}

// Anchor maps the position a reader had in an earlier layout into this one. Following
// and a reveal are what the reader asked for since, so they still decide the window;
// a reveal scrolls no further from offset than it must.
// It panics after Prepare returns or during the frame owner's read-only projection.
func (l *ScrollLayout) Anchor(offset int) {
	next := l.candidate
	next.origin = offset
	l.refine(next)
}

func (l *ScrollLayout) refine(next scrollCandidate) {
	if l.staged == nil {
		return
	}
	value := l.staged.Value()
	value.geometry = next.geometry()
	l.staged.Set(value)
	l.candidate = next
}

type scrollGeometry struct {
	offset, total, window int
}

func (s *scrollGeometry) layout(total, window int) {
	s.total, s.window = max(total, 0), max(window, 0)
	s.clamp()
}

func (s *scrollGeometry) discard(rows int) {
	rows = max(rows, 0)
	s.total = layout.Remaining(s.total, rows)
	s.offset = layout.Remaining(s.offset, rows)
	s.clamp()
}

// revealRange scrolls the least that shows the ordered rows first to last.
func (s *scrollGeometry) revealRange(first, last int) {
	if s.window <= 0 {
		return
	}
	switch {
	case first < s.offset:
		s.offset = first
	case last >= layout.Sum(s.offset, s.window):
		s.offset = min(layout.Remaining(last, s.window-1), first)
	}
	s.clamp()
}

func (s *scrollGeometry) max() int { return layout.Remaining(s.total, s.window) }

func (s *scrollGeometry) clamp() { s.offset = min(max(s.offset, 0), s.max()) }

// scrollPages multiplies a signed page count by a positive page size, saturating
// before multiplication. By then clamps the result to the actual scroll range.
func scrollPages(pages, size int) int {
	size = max(size, 1)
	switch {
	case pages > math.MaxInt/size:
		return math.MaxInt
	case pages < math.MinInt/size:
		return math.MinInt
	default:
		return pages * size
	}
}
