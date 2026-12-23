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

// ScrollRequest scrolls by Rows, toward the end if positive.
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

// Scroll is the position in content that is taller than its window. Scrolling to the end,
// or [Scroll.ToBottom], makes it follow the end as rows are added. Otherwise the same rows
// stay in view. The zero value shows the start. A Scroll must not be copied after first
// use.
type Scroll struct {
	element scene.Element
	// place finds a target that only the content can locate, in the layout that was last
	// shown. It is nil if every target is a range of rows.
	place func(target any, from scrollGeometry) scrollGeometry

	// intent is the last command. A frame reads it and never changes it.
	intent       *scrollIntent
	presentation scene.Snapshot[scrollProjection]
	// wheel keeps the fraction of a row that is left over from the reports so far.
	wheel input.WheelAccumulator
}

// scrollIntent is immutable and compared by address, so a frame that names it has shown
// exactly this command.
type scrollIntent struct {
	// from is where the user was. Each layout places the target from here, so that a small
	// old window does not scroll a larger new one too far.
	from      scrollGeometry
	following bool
	// target is in the coordinates of the content, because a resize or an edit before the
	// next frame moves the rows. Its dynamic type must be comparable.
	target any
	// held keeps the target in view until the next command.
	held bool
}

// scrollRows is a target given as a range of rows, including last.
type scrollRows struct{ first, last int }

// cursorTarget is the cursor of the content, wherever it is when the frame is made.
type cursorTarget struct{}

// Offset returns the first visible row. It can be ahead of the screen until the next frame;
// [List.Hit] and [Tree.Hit] go by what is on the screen.
func (s *Scroll) Offset() int { return s.resolved().offset }

func (s *Scroll) FollowingEnd() bool { return s.intent != nil && s.intent.following }

// By scrolls toward the end if rows is positive. Reaching the end turns following on.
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

// Discard adjusts the position after rows were removed from the start of the content. The
// same row stays in view, or the first one that is left. A window that follows stays at the
// end.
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

// Reveal scrolls as little as possible to show the rows first to last, including last, and
// stops following. A range taller than the window shows its start. The next frame decides,
// so this works before the first layout and after a resize.
func (s *Scroll) Reveal(first, last int) {
	s.publish(s.show(scrollRows{first: min(first, last), last: max(first, last)}))
}

func (s *Scroll) show(target any) bool {
	return s.change(func(now scrollIntent) scrollIntent { return scrollIntent{from: now.from, target: target} })
}

func (s *Scroll) hold(target any) bool {
	return s.change(func(now scrollIntent) scrollIntent {
		return scrollIntent{from: now.from, target: target, held: true}
	})
}

func (s *Scroll) HalfPages(n int) { s.By(scrollPages(n, s.standing().from.window/2)) }

// Pages scrolls by whole windows, less one row that stays in view.
func (s *Scroll) Pages(n int) { s.By(scrollPages(n, s.standing().from.window-1)) }

// HandleWheel scrolls by a wheel report and returns false for any other action.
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

// Stage returns the layout to draw in this frame. Input uses it once the frame is complete.
// Call it once per frame and refine the result with [ScrollLayout.Reveal]. It panics like
// [scene.Snapshot.Stage], and for a frame of another scene than the control's.
func (s *Scroll) Stage(frame scene.Frame, total, window int) ScrollLayout {
	return s.stage(frame, total, window, s.locate)
}

// stage gets place from content whose new layout has not been shown yet.
func (s *Scroll) stage(frame scene.Frame, total, window int, place func(any, scrollGeometry) scrollGeometry) ScrollLayout {
	if !s.element.IsZero() {
		requireProjection(s.element, frame)
	}
	candidate := s.candidate(total, window, place)
	staged := s.presentation.Stage(frame, scrollProjection{geometry: candidate.geometry(), intent: s.intent})
	return ScrollLayout{staged: staged, candidate: candidate}
}

// Resolve returns the offset that a window would get, and changes nothing.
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

// standing returns the last command as the last frame has left it: at the geometry of that
// frame, and without a target that it showed. Input and drawing both start from here.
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

// placeRows ignores a target that only the content can locate.
func placeRows(target any, from scrollGeometry) scrollGeometry {
	if rows, ok := target.(scrollRows); ok {
		from.revealRange(rows.first, rows.last)
	}
	return from
}

// change reports whether command asks for anything new.
func (s *Scroll) change(command func(now scrollIntent) scrollIntent) bool {
	requireMutable(s.element)
	now := s.standing()
	next := command(now)
	if next == now {
		return false
	}
	installed := next // &next would allocate for a repeated command too.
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

// scrollCandidate keeps everything that decides the window of a frame, so that refinements
// give the same window in any order.
type scrollCandidate struct {
	origin        int // not clamped yet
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

// ScrollLayout is the scroll position of the frame being prepared. Its methods panic once
// the preparation has ended. It must not be copied after first use.
type ScrollLayout struct {
	_         identity.NoCopy
	staged    *scene.Staged[scrollProjection]
	candidate scrollCandidate
}

func (l *ScrollLayout) Offset() int {
	if l.staged == nil {
		return 0
	}
	return l.staged.Value().geometry.offset
}

// Reveal scrolls this frame as little as possible to show the rows first to last. It does
// not turn following off.
func (l *ScrollLayout) Reveal(first, last int) {
	next := l.candidate
	next.target, next.place = scrollRows{first: min(first, last), last: max(first, last)}, placeRows
	l.refine(next)
}

// Resize changes the height of the window for this frame.
func (l *ScrollLayout) Resize(window int) {
	next := l.candidate
	next.window = window
	l.refine(next)
}

// Anchor starts from offset, where the user was in an earlier layout. Following and a
// reveal still take precedence.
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

// revealRange expects first <= last and scrolls as little as possible.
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

// scrollPages saturates instead of overflowing.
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
