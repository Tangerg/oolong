package base

import (
	"image"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
)

type GestureKind uint8

const (
	TranscriptClick GestureKind = iota + 1
	TranscriptDrag
	TranscriptWord
	TranscriptLine
)

// TranscriptGesture is a completed click, drag or multiple click. Block and Row are where
// it began, with Row counted within the block. Range is the selection, which a single click
// does not have.
type TranscriptGesture struct {
	Kind  GestureKind
	Block BlockID
	Row   int
	Range TextRange
}

func (t *Transcript) handleEvent(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok {
		return t.keys.Answer(event)
	}
	return event.Result(!t.closed && t.handleMouse(event, mouse))
}

func (t *Transcript) handleMouse(event scene.Event, mouse input.Mouse) bool {
	if t.scroll.HandleWheel(mouse) {
		t.selection.cancel()
		return true
	}
	switch mouse.Action {
	case input.MouseCancel:
		t.selection.cancel()
		return false
	case input.MouseUp:
		return mouse.Releases(input.ButtonLeft) && t.release(event, mouse)
	case input.MouseDown:
		return t.press(event, mouse)
	case input.MouseDrag:
		return t.drag(event, mouse)
	default:
		return false
	}
}

// presented returns the layout that the pointer was aimed at, unless the transcript has
// changed since. Layouts with one key are the same.
func (t *Transcript) presented(event scene.Event) (layout TranscriptLayout, current bool) {
	key, ok := event.Read(&t.presentation, func(shown transcriptPresentation) transcriptLayoutKey {
		layout = shown.layout
		return layout.key
	})
	return layout, ok && key.revision == t.revision
}

// pointAt returns the cell under the pointer in the layout that it was aimed at.
func (t *Transcript) pointAt(event scene.Event, mouse input.Mouse, nearest bool) (Point, bool) {
	type cell struct {
		at Point
		ok bool
	}
	hit, _ := event.Read(&t.presentation, func(shown transcriptPresentation) cell {
		at, ok := shown.pointAt(mouse.Pos, nearest)
		return cell{at: at, ok: ok}
	})
	return hit.at, hit.ok
}

func (t *Transcript) press(event scene.Event, mouse input.Mouse) bool {
	shown, current := t.presented(event)
	at, ok := t.pointAt(event, mouse, false)
	if mouse.Button != input.ButtonLeft || !current || !ok {
		t.selection.Done()
		return false
	}
	handled, changed := t.selection.press(mouse, shown, at)
	pressed, row, found := shown.At(at.Row)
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

func (t *Transcript) release(event scene.Event, mouse input.Mouse) bool {
	s := &t.selection
	g := s.gesture
	s.gesture = TranscriptGesture{}
	released := s.release()
	if g.Block == 0 {
		return released
	}
	shown, current := t.presented(event)
	if !current {
		return true
	}
	if s.Active() {
		if g.Kind == TranscriptClick {
			g.Kind = TranscriptDrag
		}
		if _, err := s.selected(shown); err != nil {
			return true
		}
		g.Range.Start, g.Range.End = s.Range()
	} else {
		at, hit := t.pointAt(event, mouse, false)
		id, row, found := shown.At(at.Row)
		if !hit || !found || id != g.Block || row != g.Row || g.Kind != TranscriptClick {
			return true
		}
	}
	if t.policy.gesture != nil {
		t.policy.gesture(g)
	}
	return true
}

func (t *Transcript) drag(event scene.Event, mouse input.Mouse) bool {
	if !t.selection.Dragging() || !mouse.Drags(input.ButtonLeft) {
		return false
	}
	shown, current := t.presented(event)
	at, ok := t.pointAt(event, mouse, true)
	if !current || !ok {
		return false
	}
	t.selection.gesture.Kind = TranscriptDrag
	selected, ok := shown.hit(at, true)
	if !ok {
		return false
	}
	if selected.Start.Before(t.selection.Anchor()) {
		return t.selection.Extend(shown, selected.Start)
	}
	return t.selection.Extend(shown, selected.End)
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
