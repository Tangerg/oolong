package anim

import "slices"

type Keyframe struct {
	At    uint64
	Value float64
}

// Timeline interpolates through keyframes. The zero value holds zero.
type Timeline struct {
	frames []Keyframe
	// Ease shapes the interval between two keyframes; nil is linear. Value panics if
	// it leads to a number that is not finite.
	Ease func(t float64) float64
	Loop bool

	tick uint64
}

func NewTimeline(frames ...Keyframe) *Timeline {
	t := &Timeline{}
	t.SetFrames(frames)
	return t
}

// SetFrames copies frames and starts from the beginning. It panics, keeping the
// previous frames, unless ticks strictly increase and values are finite.
func (t *Timeline) SetFrames(frames []Keyframe) {
	for i, frame := range frames {
		requireFinite(frame.Value)
		if i > 0 && frame.At <= frames[i-1].At {
			panic("anim: timeline frames are not strictly increasing")
		}
	}
	t.frames = slices.Clone(frames)
	t.tick = 0
}

// Frames returns a copy.
func (t *Timeline) Frames() []Keyframe { return slices.Clone(t.frames) }

// Tick advances one step. At the end it starts over if Loop is set, and does
// nothing otherwise.
func (t *Timeline) Tick() {
	if t.Loop {
		span := t.Span()
		switch span {
		case 0:
			t.tick = 0
		case ^uint64(0):
			// The wrap of uint64 is this cycle's own; span+1 would be a zero modulus.
			t.tick++
		default:
			t.tick = (t.tick + 1) % (span + 1)
		}
		return
	}
	if !t.Done() {
		t.tick++
	}
}

func (t *Timeline) Reset() { t.tick = 0 }

func (t *Timeline) At() uint64 { return t.tick }

func (t *Timeline) Span() uint64 {
	if len(t.frames) == 0 {
		return 0
	}
	return t.frames[len(t.frames)-1].At
}

// Done is never true while Loop is set.
func (t *Timeline) Done() bool { return !t.Loop && t.tick >= t.Span() }

// Value holds the first and last keyframes outside their interval.
func (t *Timeline) Value() float64 {
	if len(t.frames) == 0 {
		return 0
	}
	first := t.frames[0]
	if t.tick <= first.At {
		return first.Value
	}
	for i := 1; i < len(t.frames); i++ {
		to := t.frames[i]
		if t.tick > to.At {
			continue
		}
		if t.tick == to.At {
			return to.Value
		}
		from := t.frames[i-1]
		span := to.At - from.At
		at := float64(t.tick-from.At) / float64(span)
		value := interpolate(from.Value, to.Value, t.shape(at))
		requireFinite(value)
		return value
	}
	return t.frames[len(t.frames)-1].Value
}

func (t *Timeline) shape(at float64) float64 {
	if t.Ease == nil {
		return at
	}
	weight := t.Ease(at)
	requireFinite(weight)
	return weight
}
