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
// does not have. Changed is set if the block has changed since it was pressed, so that Row
// can show something else by now. Only a single click survives such a change.
type TranscriptGesture struct {
	Kind    GestureKind
	Block   BlockID
	Row     int
	Range   TextRange
	Changed bool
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

// transcriptHit is a cell of a block. Layouts that agree on it show the same text there.
type transcriptHit struct {
	block    BlockID
	revision uint64
	width    int
	cell     Point
}

// transcriptSpot is a hit, with the layout that showed it and its cell there.
type transcriptSpot struct {
	hit    transcriptHit
	layout TranscriptLayout
	at     Point
}

// under returns the spot that the pointer was aimed at. It is zero beside the blocks and
// while the answer is not known.
func (t *Transcript) under(event scene.Event, point image.Point, nearest bool) transcriptSpot {
	var spot transcriptSpot
	var known bool
	spot.hit, known = event.Read(&t.presentation, func(shown transcriptPresentation) transcriptHit {
		at, ok := shown.pointAt(point, nearest)
		id, row, found := shown.layout.At(at.Row)
		if !ok || !found {
			return transcriptHit{}
		}
		spot.layout, spot.at = shown.layout, at
		block, _ := shown.layout.placed(id)
		return transcriptHit{block: id, revision: block.revision, width: shown.layout.Width(), cell: Point{Row: row, Col: at.Col}}
	})
	if !known {
		return transcriptSpot{}
	}
	return spot
}

func (t *Transcript) press(event scene.Event, mouse input.Mouse) bool {
	s := &t.selection
	spot := t.under(event, mouse.Pos, false)
	if mouse.Button != input.ButtonLeft || t.Item(spot.hit.block) == nil {
		s.Done()
		return false
	}
	// A run of clicks ends when the text that it began on has moved or changed.
	if t.under(event, s.clicks.at, false).hit != s.pressed {
		s.clicks.Reset()
	}
	handled, changed := s.press(mouse, spot, t.shows(spot.hit.block, spot.hit.revision))
	if t.setCurrent(spot.hit.block) || changed {
		t.element.Invalidate()
	}
	return handled
}

// drag is part of an accepted press, even if there is nothing to select.
func (t *Transcript) drag(event scene.Event, mouse input.Mouse) bool {
	s := &t.selection
	if s.gesture == 0 && !s.Dragging() || !mouse.Drags(input.ButtonLeft) {
		return false
	}
	spot := t.under(event, mouse.Pos, true)
	if s.gesture == TranscriptClick {
		if spot.hit == s.pressed {
			return true
		}
		s.gesture = TranscriptDrag
	}
	cell, ok := spot.layout.hit(spot.at, true)
	if !ok || !s.Dragging() {
		return true
	}
	end := cell.End
	if cell.Start.Before(s.anchor) {
		end = cell.Start
	}
	if shown := t.Layout(); t.unchanged(shown, s.anchor.Content, end.Content) {
		s.Extend(shown, end)
	}
	return true
}

// unchanged reports whether the blocks from one to the other are still as l shows them.
func (t *Transcript) unchanged(l TranscriptLayout, one, other BlockID) bool {
	first, last := min(one, other), max(one, other)
	if t.Item(first) == nil {
		return false
	}
	for id, block := range l.from(first) {
		if id > last {
			break
		}
		if !t.shows(id, block.revision) {
			return false
		}
	}
	return true
}

func (t *Transcript) release(event scene.Event, mouse input.Mouse) bool {
	s := &t.selection
	kind, released := s.gesture, s.release()
	s.gesture = 0
	block, row := s.pressed.block, s.pressed.cell.Row
	if kind == 0 || t.Item(block) == nil {
		return released || kind != 0
	}
	gesture := TranscriptGesture{Kind: kind, Block: block, Row: row, Changed: !t.shows(block, s.pressed.revision)}
	if s.Active() {
		if kind == TranscriptClick {
			gesture.Kind = TranscriptDrag
		}
		var err error
		if gesture.Range, err = s.selected(t.Layout()); err != nil {
			return true
		}
	} else if hit := t.under(event, mouse.Pos, false).hit; kind != TranscriptClick || hit.block != block || hit.cell.Row != row {
		return true
	}
	if t.policy.gesture != nil {
		t.policy.gesture(gesture)
	}
	return true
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
