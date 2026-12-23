// Package layout divides a space along one axis. A [Slot] says how much it wants and a
// [Flow] what it gets; callers nest the results. An invalid enum value panics before any
// measurer runs, also for an empty space. The Validate methods report it as an error.
package layout

import (
	"errors"
	"fmt"
	"image"
	"slices"
)

// Sizing is how much of an axis a slot wants. Create one with [Fixed], [Part], [Flex] or
// [Measured]. The zero value wants nothing.
type Sizing struct {
	kind             sizingKind
	amount, whole    int
	minimum, maximum int
}

// IsZero tells an unset Sizing from Fixed(0).
func (s Sizing) IsZero() bool { return s.kind == zeroSizing }

type sizingKind uint8

const (
	zeroSizing sizingKind = iota
	fixedSizing
	partSizing
	flexSizing
	measuredSizing
)

// Fixed wants exactly n.
func Fixed(n int) Sizing { return Sizing{kind: fixedSizing, amount: max(n, 0)} }

// Part wants a fraction of the whole axis: Part(1, 2) is half of it, whatever else is
// there. A whole of zero wants nothing.
func Part(part, whole int) Sizing {
	return Sizing{kind: partSizing, amount: max(part, 0), whole: max(whole, 0)}
}

// Flex wants a share of what the other slots leave. Only the ratio of the shares
// matters, and very large ones saturate.
func Flex(share int) Sizing { return Sizing{kind: flexSizing, amount: max(share, 0)} }

// Measured wants what [Slot.Of] asks for, within bounds. A zero maximum means no limit.
// A maximum below the minimum panics.
func Measured(minimum, maximum int) Sizing {
	minimum, maximum = max(minimum, 0), max(maximum, 0)
	if maximum > 0 && maximum < minimum {
		panic("layout: measured maximum is below minimum")
	}
	return Sizing{
		kind: measuredSizing, minimum: minimum, maximum: maximum,
	}
}

// AtLeast gives a fractional, flexible or measured sizing a floor. It panics for a fixed
// or zero sizing, and for a floor above the maximum of a measured one.
func (s Sizing) AtLeast(minimum int) Sizing {
	minimum = max(minimum, 0)
	switch s.kind {
	case partSizing, flexSizing:
		s.minimum = minimum
	case measuredSizing:
		if s.maximum > 0 && s.maximum < minimum {
			panic("layout: minimum is above measured maximum")
		}
		s.minimum = minimum
	default:
		panic("layout: minimum requires part, flex, or measured sizing")
	}
	return s
}

type Slot struct {
	Size Sizing
	// Of measures the content of a [Measured] slot, and of any slot when the flow
	// measures its cross extent. Without it a measured slot gets its floor.
	Of Measurer
	// Cross places the item across the other axis. The zero value fills it.
	Cross Cross
}

type Cross struct {
	// Size is how much of the other axis the item takes. Zero is all of it.
	Size  int
	Align Align
}

func (c Cross) place(r image.Rectangle, a Axis, across int) image.Rectangle {
	if c.Size <= 0 || c.Size >= across {
		return r
	}
	at := c.Align.Offset(across, c.Size)
	if a == Across {
		return image.Rect(r.Min.X, r.Min.Y+at, r.Max.X, r.Min.Y+at+c.Size)
	}
	return image.Rect(r.Min.X+at, r.Min.Y, r.Min.X+at+c.Size, r.Max.Y)
}

type Axis uint8

const (
	Down Axis = iota
	Across
)

var ErrInvalidAxis = errors.New("layout: invalid axis")

func (a Axis) Validate() error {
	if a > Across {
		return fmt.Errorf("%w: %d", ErrInvalidAxis, a)
	}
	return nil
}

// Flow divides an axis among slots.
type Flow struct {
	Axis Axis
	// Gap goes between each slot and the next, also beside a slot without room, so that
	// a value that becomes empty does not move the others.
	Gap int
}

// Rects returns the rectangle of each slot. It panics for an invalid axis or alignment.
func (f Flow) Rects(space image.Point, slots []Slot) []image.Rectangle {
	space.X, space.Y = max(space.X, 0), max(space.Y, 0)
	total, across := space.Y, space.X
	if f.Axis == Across {
		total, across = space.X, space.Y
	}
	sizes := f.Divide(total, across, slots)

	rects := make([]image.Rectangle, len(slots))
	at := 0
	gap := max(f.Gap, 0)
	for i, size := range sizes {
		var r image.Rectangle
		if f.Axis == Across {
			r = image.Rect(at, 0, at+size, space.Y)
		} else {
			r = image.Rect(0, at, space.X, at+size)
		}
		rects[i] = slots[i].Cross.place(r, f.Axis, across)
		at = min(Sum(at, size), total)
		at += min(gap, total-at)
	}
	return rects
}

// Divide returns the size of each slot. It panics for an invalid axis or alignment.
func (f Flow) Divide(total, across int, slots []Slot) []int {
	if err := f.validate(slots); err != nil {
		panic(err)
	}
	available := max(total, 0)
	return divide(f.Axis, Remaining(available, f.gaps(len(slots))), across, slots)
}

// Wanted returns how much of the divided axis the slots ask for, gaps included. It
// panics for an invalid axis or alignment.
func (f Flow) Wanted(across int, slots []Slot) int {
	if err := f.validate(slots); err != nil {
		panic(err)
	}
	wanted, gaps := wanted(f.Axis, across, slots), f.gaps(len(slots))
	return Sum(wanted, gaps)
}

// CrossWanted returns how much of the other axis the slots ask for when the divided one
// has total. A measured slot whose size depends on that answer is taken at the most it
// can get. It panics for an invalid axis or alignment.
func (f Flow) CrossWanted(total int, slots []Slot) int {
	requests := slices.Clone(slots)
	for i := range requests {
		requests[i].Of = nil
	}
	sizes := f.Divide(total, 0, requests)
	axis := Across
	if f.Axis == Across {
		axis = Down
	}
	remaining := Remaining(total, f.gaps(len(slots)))
	extent := 0
	for i, slot := range slots {
		available := sizes[i]
		if slot.Size.kind == measuredSizing {
			available = remaining
			if slot.Size.maximum > 0 {
				available = min(available, slot.Size.maximum)
			}
		}
		if slot.Size.kind != flexSizing {
			remaining = Remaining(remaining, sizes[i])
		}
		if available > 0 {
			if slot.Cross.Size > 0 {
				extent = max(extent, slot.Cross.Size)
			} else if slot.Of != nil {
				extent = max(extent, slot.Of.Measure(axis, available))
			}
		}
	}
	return extent
}

func (f Flow) validate(slots []Slot) error {
	if err := f.Axis.Validate(); err != nil {
		return err
	}
	for i, slot := range slots {
		if err := slot.Cross.Align.Validate(); err != nil {
			return fmt.Errorf("layout: slot %d: %w", i, err)
		}
	}
	return nil
}

func (f Flow) gaps(slots int) int {
	if f.Gap <= 0 || slots < 2 {
		return 0
	}
	if f.Gap > maxInt/(slots-1) {
		return maxInt
	}
	return f.Gap * (slots - 1)
}

func wanted(axis Axis, across int, slots []Slot) int {
	across = max(across, 0)
	total := 0
	for _, slot := range slots {
		total = Sum(total, slot.wanted(axis, across))
	}
	return total
}

// Before there is a total, a fraction and a share ask only for their floor.
func (s Slot) wanted(axis Axis, across int) int {
	switch s.Size.kind {
	case fixedSizing:
		return s.Size.amount
	case partSizing, flexSizing:
		return s.Size.minimum
	case measuredSizing:
		want := s.Size.minimum
		if s.Of != nil {
			if s.Cross.Size > 0 {
				across = min(across, s.Cross.Size)
			}
			want = max(s.Of.Measure(axis, across), s.Size.minimum)
		}
		if s.Size.maximum > 0 {
			want = min(want, s.Size.maximum)
		}
		return want
	default:
		return 0
	}
}

// The sizes add up to at most total.
func divide(axis Axis, total, across int, slots []Slot) []int {
	d := division{
		axis:    axis,
		total:   max(total, 0),
		across:  max(across, 0),
		slots:   slots,
		sizes:   make([]int, len(slots)),
		maxFlex: maxInt / max(len(slots), 1),
	}
	d.left = d.total
	d.reserve()
	d.distribute()
	return d.sizes
}

type division struct {
	axis          Axis
	total, across int
	left, flex    int
	maxFlex       int
	slots         []Slot
	sizes         []int
}

func (d *division) reserve() {
	for i, slot := range d.slots {
		switch slot.Size.kind {
		case flexSizing:
			d.flex += d.share(slot)
		case partSizing:
			// A part is of the whole axis, not of what is left.
			want := Scale(d.total, slot.Size.amount, slot.Size.whole)
			d.allocate(i, max(want, slot.Size.minimum))
		default:
			d.allocate(i, slot.wanted(d.axis, d.across))
		}
	}
}

// distribute divides what is left among the flexible slots. A slot whose share is below
// its floor gets the floor first; clamping afterwards would let the order of the slots
// decide who gets less.
func (d *division) distribute() {
	settled, room, weight := d.pinFloors()
	// The last slot with a share takes the remainder. One with only a floor asked for no
	// share.
	if last := d.allocateFlex(settled, room, weight); last >= 0 && d.left > 0 {
		d.sizes[last] += d.left
		d.left = 0
	}
}

// pinFloors settles the slots whose share is below their floor. Each one leaves less for
// the others and can push another below its own, so it repeats until nothing changes.
func (d *division) pinFloors() (settled []bool, room, weight int) {
	settled = make([]bool, len(d.slots))
	room, weight = d.left, d.flex
	for pinning := true; pinning; {
		pinning = false
		for i, slot := range d.slots {
			if slot.Size.kind != flexSizing || settled[i] {
				continue
			}
			share := d.share(slot)
			want := 0
			if weight > 0 {
				want = Scale(room, share, weight)
			}
			if want >= slot.Size.minimum {
				continue
			}
			settled[i], pinning = true, true
			room, weight = Remaining(room, slot.Size.minimum), weight-share
		}
	}
	return settled, room, weight
}

func (d *division) allocateFlex(settled []bool, room, weight int) int {
	lastWeighted := -1
	for i, slot := range d.slots {
		if slot.Size.kind != flexSizing {
			continue
		}
		share := d.share(slot)
		want := slot.Size.minimum
		if !settled[i] && weight > 0 {
			want = Scale(room, share, weight)
		}
		d.allocate(i, want)
		if share > 0 && !settled[i] {
			lastWeighted = i
		}
	}
	return lastWeighted
}

func (d *division) share(slot Slot) int { return min(slot.Size.amount, d.maxFlex) }

func (d *division) allocate(index, want int) {
	d.sizes[index] = min(max(want, 0), d.left)
	d.left -= d.sizes[index]
}

const (
	maxInt = int(^uint(0) >> 1)
	minInt = -maxInt - 1
)
