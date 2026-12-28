package scene

import (
	"image"
	"slices"
	"time"
)

// inputGeometry is what the goroutine that captures input may read: the last committed
// frames, the oldest first, and the one that is being prepared. It must not look into that
// one, which is not settled yet.
type inputGeometry struct {
	layouts []*layoutSnapshot
	pending *layoutSnapshot
}

// aim is what was known of the terminal when a pointer arrived. A fast writer can show the
// pending frame before the commit gives it a sequence, so whether that one counts is decided
// when the input is handled.
type aim struct {
	frames         shownFrames
	pending        *layoutSnapshot
	written, begun uint64
}

// shownAt aims at the last frame that had certainly been shown by then, and at those after
// it that may have been. Without a certain one nothing is known, because that frame is no
// longer kept or there was none.
func (g inputGeometry) shownAt(at time.Time, written, begun uint64) aim {
	aimed := aim{pending: g.pending, written: written, begun: begun}
	end := len(g.layouts)
	for end > 0 && (g.layouts[end-1].sequence > begun || at.Before(g.layouts[end-1].since)) {
		end--
	}
	for first := end - 1; first >= 0; first-- {
		if frame := g.layouts[first]; frame.sequence <= written && at.After(frame.since) {
			aimed.frames = g.layouts[first:end]
			break
		}
	}
	return aimed
}

// shownAs is for a source that has seen the frame with this sequence. It returns false if
// that frame is no longer kept.
func (g inputGeometry) shownAs(sequence uint64) (aim, bool) {
	aimed := aim{pending: g.pending, written: sequence, begun: sequence}
	for i, frame := range slices.Backward(g.layouts) {
		if frame.sequence <= sequence {
			aimed.frames = g.layouts[i : i+1]
			return aimed, true
		}
	}
	return aimed, len(g.layouts) == 0 && g.pending != nil
}

// settled returns the frames. It must wait until the pending one is committed or aborted.
func (a aim) settled() shownFrames {
	late := a.pending
	if late == nil || late.sequence == 0 || late.sequence > a.begun || !late.since.IsZero() {
		// An aborted frame was never shown, and one without output only after the commit.
		return a.frames
	}
	if late.sequence <= a.written {
		return just(late)
	}
	if len(a.frames) == 0 {
		return nil
	}
	return append(slices.Clip(a.frames), late)
}

// shownFrames may each have been on the terminal when a pointer was there, the oldest first.
// Usually that is one frame, and during a write also the one before. What they do not agree
// on is not known.
type shownFrames []*layoutSnapshot

func just(frame *layoutSnapshot) shownFrames {
	if frame == nil {
		return nil
	}
	return shownFrames{frame}
}

// agreed returns the answer that all frames give.
func (s shownFrames) agreed[R comparable](ask func(*layoutSnapshot) (R, bool)) (R, bool) {
	var none, answer R
	for i, frame := range s {
		next, ok := ask(frame)
		if !ok || i > 0 && next != answer {
			return none, false
		}
		answer = next
	}
	return answer, len(s) > 0
}

// placement is all that an event depends on. The size of a target does not matter to it.
type placement struct {
	origin  image.Point
	content ContentVersion
}

func (s shownFrames) lookup(target Target) (placement, bool) {
	return s.agreed(func(frame *layoutSnapshot) (placement, bool) {
		placed, ok := frame.lookup(target)
		return placement{origin: placed.area.Min, content: placed.content}, ok
	})
}

// hit returns the topmost target that takes the pointer at a point, which is zero if there
// is none.
func (s shownFrames) hit(at image.Point) (target Target, known bool) {
	return s.agreed(func(frame *layoutSnapshot) (Target, bool) { return frame.hit(at), true })
}

// current is the rule for everything that reads coordinates: the frames are committed and
// were not invalidated.
func (r *Root) current(frames shownFrames) bool {
	epoch, ok := frames.agreed(func(frame *layoutSnapshot) (*geometryEpoch, bool) { return frame.epoch, true })
	return ok && epoch == r.geometryEpoch
}

// currentGeometry reports whether the frames showed n with the content it has now.
func (r *Root) currentGeometry(n *node, frames shownFrames) bool {
	if !r.current(frames) {
		return false
	}
	placed, ok := frames.lookup(n.target())
	return ok && r.contentVersion(n) == placed.content
}

func (r *Root) history() inputGeometry {
	if published := r.published.Load(); published != nil {
		return *published
	}
	return inputGeometry{}
}
