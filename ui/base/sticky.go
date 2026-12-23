package base

import (
	"slices"
	"sort"

	"github.com/Tangerg/oolong/ui/core/anim"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/fifo"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// Sticky finds the header to pin at the top while content scrolls: the last of its blocks
// that starts above the view. The next one pushes it out. The caller draws it. The zero
// value pins nothing. A Sticky must not be copied after first use.
type Sticky struct {
	_       identity.NoCopy
	element scene.Element

	blocks    fifo.Queue[BlockID]
	minHeight int
	gap       int
}

type StickyConfig struct {
	Blocks []BlockID
	// MinHeight is the height to which a header shrinks before it scrolls away. Zero means
	// that it does not shrink.
	MinHeight int
	// Gap is the number of empty rows below a pinned header.
	Gap int
}

// NewSticky panics for a negative MinHeight or Gap, and like [Sticky.SetBlocks].
func NewSticky(config StickyConfig) *Sticky {
	requireNonNegative("sticky MinHeight", config.MinHeight)
	requireNonNegative("sticky Gap", config.Gap)
	s := &Sticky{minHeight: config.MinHeight, gap: config.Gap}
	s.SetBlocks(config.Blocks)
	return s
}

// SetBlocks replaces the blocks that can be pinned. It panics unless their IDs are nonzero
// and ascending.
func (s *Sticky) SetBlocks(blocks []BlockID) {
	if s.setBlocks(blocks) {
		s.element.Invalidate()
	}
}

func (s *Sticky) setBlocks(blocks []BlockID) bool {
	requireMutable(s.element)
	requireStickyOrder(blocks, 0)
	if slices.Equal(s.Blocks(), blocks) {
		return false
	}
	s.blocks.Clear()
	s.blocks.Push(blocks...)
	return true
}

// Add appends blocks that can be pinned. It panics unless their IDs continue in ascending
// order.
func (s *Sticky) Add(blocks ...BlockID) {
	requireMutable(s.element)
	var last BlockID
	if s.blocks.Len() > 0 {
		last = s.blocks.At(s.blocks.Len() - 1)
	}
	requireStickyOrder(blocks, last)
	if len(blocks) > 0 {
		s.blocks.Push(blocks...)
		s.element.Invalidate()
	}
}

func requireStickyOrder(blocks []BlockID, after BlockID) {
	for _, id := range blocks {
		if id <= after {
			panic("base: sticky block identities must be nonzero and strictly increasing")
		}
		after = id
	}
}

func (s *Sticky) Blocks() []BlockID {
	return slices.Collect(s.blocks.Values())
}

func (s *Sticky) Len() int {
	return s.blocks.Len()
}

// Pinned is the header to draw in one frame.
type Pinned struct {
	Block   BlockID
	Height  int
	ClipTop int
	// Rows is the space that the header and the gap below it take at the top of the view.
	Rows int
	// Fade falls from one toward zero as the next header pushes this one out.
	Fade float64
}

func (p Pinned) Visible() int { return max(p.Height-p.ClipTop, 0) }

// At returns the header for a view of t with this many rows, starting at from. It returns
// false while the first row of the block itself is visible.
func (s *Sticky) At(t TranscriptLayout, from, rows int) (Pinned, bool) {
	reading, _, ok := t.At(from)
	if !ok || rows <= 0 {
		return Pinned{}, false
	}
	next := s.from(reading + 1)
	if next == 0 {
		return Pinned{}, false
	}
	id := s.blocks.At(next - 1)
	top, height, ok := t.Extent(id)
	if !ok || height == 0 || top >= from {
		return Pinned{}, false
	}

	p := Pinned{Block: id, Height: height}
	if s.minHeight > 0 {
		p.Height = max(min(height, height-(from-top)), s.minHeight)
		p.Height = min(p.Height, height)
	}
	p.Rows = layout.Sum(p.Height, s.gap)
	p.Fade = 1

	if next < s.blocks.Len() {
		// A block added since this layout has no place in it yet.
		if following, _, ok := t.Extent(s.blocks.At(next)); ok && following-from < p.Rows {
			room := following - from
			p.ClipTop = min(p.Rows-max(room, 0), p.Height)
			p.Rows = max(room, 0)
			if p.Height > 0 {
				p.Fade = anim.EaseOutCubic(float64(p.Visible()) / float64(p.Height))
			}
		}
	}
	if p.Rows <= 0 {
		return Pinned{}, false
	}
	return p, true
}

// from returns the index of the first block at or after id.
func (s *Sticky) from(id BlockID) int {
	return sort.Search(s.blocks.Len(), func(i int) bool { return s.blocks.At(i) >= id })
}

// DiscardBefore forgets the blocks before first. A [Transcript] does this itself for the
// items it drops.
func (s *Sticky) DiscardBefore(first BlockID) {
	if s.discardBefore(first) {
		s.element.Invalidate()
	}
}

func (s *Sticky) discardBefore(first BlockID) bool {
	requireMutable(s.element)
	n := s.from(first)
	s.blocks.Discard(n)
	return n > 0
}

func (s *Sticky) MinHeight() int { return s.minHeight }

// SetMinHeight panics for a negative height. Zero means that headers do not shrink.
func (s *Sticky) SetMinHeight(value int) {
	requireNonNegative("sticky MinHeight", value)
	setting.Assign(s.element, &s.minHeight, value)
}

func (s *Sticky) Gap() int { return s.gap }

// SetGap panics for a negative gap.
func (s *Sticky) SetGap(value int) {
	requireNonNegative("sticky Gap", value)
	setting.Assign(s.element, &s.gap, value)
}
