package base

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// GestureKind identifies the completed operation, independent of the binding.
type GestureKind uint8

const (
	TranscriptClick GestureKind = iota + 1
	TranscriptDrag
	TranscriptWord
	TranscriptLine
)

// TranscriptGesture names the pressed block and zero-based visual row within it.
// Range is the committed selection for drag, word and line gestures.
type TranscriptGesture struct {
	Kind  GestureKind
	Block BlockID
	Row   int
	Range TextRange
}

func (t *Transcript) handle(event scene.Event) scene.EventResult {
	if t.closed {
		return scene.EventResult{}
	}
	presented, valid := event.Read(&t.presentation)
	return event.Result(t.handleInput(event.Input(), presented, valid))
}

// Handle changes reading intent through the same owner used by scene actions.
// It panics if the transcript is closed or its scene forbids model mutation.
func (t *Transcript) Handle(event input.Event) bool {
	return t.handleInput(event, t.presentation.Value(), true)
}

func (t *Transcript) handleInput(event input.Event, presented transcriptPresentation, valid bool) bool {
	t.assertMutable()
	mouse, ok := event.(input.Mouse)
	if !ok {
		return t.keys.handle(event, &t.element, scrollKeys, t.Do)
	}
	if t.scroll.HandleWheel(mouse) {
		t.selection.cancel()
		return true
	}
	switch mouse.Action {
	case input.MouseCancel:
		t.selection.cancel()
		return false
	case input.MouseUp:
		return mouse.Releases(input.ButtonLeft) && t.release(mouse, presented, valid)
	case input.MouseDown:
		if !valid {
			return false
		}
		return t.press(mouse, presented)
	case input.MouseDrag:
		if !valid {
			return false
		}
		return t.drag(mouse, presented)
	default:
		return false
	}
}

func (t *Transcript) press(mouse input.Mouse, p transcriptPresentation) bool {
	at, ok := p.pointAt(mouse.Pos, false)
	if mouse.Button != input.ButtonLeft || p.layout.key.revision != t.revision || !ok {
		t.selection.Done()
		return false
	}
	handled, changed := t.selection.press(mouse, p.layout, at)
	pressed, row, found := p.layout.At(at.Row)
	t.selection.gesture = TranscriptGesture{}
	if found && handled {
		kind := TranscriptClick
		if !t.selection.Dragging() {
			kind = TranscriptWord
			if t.selection.clicks.count == lineClicks {
				kind = TranscriptLine
			}
		}
		t.selection.gesture = TranscriptGesture{Kind: kind, Block: pressed, Row: row}
	}
	if found && t.setCurrent(pressed) || changed {
		t.element.Invalidate()
	}
	return handled
}

func (t *Transcript) release(mouse input.Mouse, p transcriptPresentation, valid bool) bool {
	s := &t.selection
	g := s.gesture
	s.gesture = TranscriptGesture{}
	released := s.release()
	if g.Block == 0 {
		return released
	}
	if !valid || p.layout.key.revision != t.revision {
		return true
	}
	if s.Active() {
		if g.Kind == TranscriptClick {
			g.Kind = TranscriptDrag
		}
		if _, _, err := s.selected(p.layout); err != nil {
			return true
		}
		g.Range.Start, g.Range.End = s.Range()
	} else {
		at, hit := p.pointAt(mouse.Pos, false)
		id, row, found := p.layout.At(at.Row)
		if !hit || !found || id != g.Block || row != g.Row || g.Kind != TranscriptClick {
			return true
		}
	}
	if t.policy.gesture != nil {
		t.policy.gesture(g)
	}
	return true
}

func (t *Transcript) drag(mouse input.Mouse, p transcriptPresentation) bool {
	if !t.selection.Dragging() || !mouse.Drags(input.ButtonLeft) {
		return false
	}
	if p.layout.key.revision != t.revision {
		return false
	}
	at, ok := p.pointAt(mouse.Pos, true)
	if !ok {
		return false
	}
	t.selection.gesture.Kind = TranscriptDrag
	selected, ok := p.layout.hit(at, true)
	if !ok {
		return false
	}
	if selected.Start.Before(t.selection.Anchor()) {
		return t.selection.Extend(p.layout, selected.Start)
	}
	return t.selection.Extend(p.layout, selected.End)
}

type transcriptPresentation struct {
	layout                TranscriptLayout
	body, header, visible image.Rectangle
	bodyFrom, headerFrom  int
}

func (p transcriptPresentation) pointAt(point image.Point, nearest bool) (Point, bool) {
	if p.visible.Empty() || !nearest && !point.In(p.visible) {
		return Point{}, false
	}
	if nearest {
		point.X = min(max(point.X, p.visible.Min.X), p.visible.Max.X-1)
		point.Y = min(max(point.Y, p.visible.Min.Y), p.visible.Max.Y-1)
	}

	area, first := p.body, p.bodyFrom
	switch {
	case point.In(p.header):
		area, first = p.header, p.headerFrom
	case point.In(p.body):
	case nearest:
		clip := p.body.Intersect(p.visible)
		header := p.header.Intersect(p.visible)
		if !header.Empty() && (point.Y < p.body.Min.Y || clip.Empty()) {
			area, first, clip = p.header, p.headerFrom, header
		}
		if clip.Empty() {
			return Point{}, false
		}
		point.X = min(max(point.X, clip.Min.X), clip.Max.X-1)
		point.Y = min(max(point.Y, clip.Min.Y), clip.Max.Y-1)
	default:
		return Point{}, false
	}
	return Point{Row: first + (point.Y - area.Min.Y), Col: point.X - area.Min.X}, true
}
