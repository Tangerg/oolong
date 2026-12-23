package layout

import (
	"errors"
	"fmt"
	"image"
)

type Anchor uint8

const (
	Middle Anchor = iota
	TopLeft
	Top
	TopRight
	Left
	Right
	BottomLeft
	Bottom
	BottomRight
)

var ErrInvalidAnchor = errors.New("layout: invalid anchor")

func (a Anchor) Validate() error {
	if a > BottomRight {
		return fmt.Errorf("%w: %d", ErrInvalidAnchor, a)
	}
	return nil
}

// Placement puts a rectangle inside a space, never past its edges.
type Placement struct {
	Anchor Anchor
	// Width and Height are the rectangle's size. Zero means all the space inside
	// Margin.
	Width, Height int
	// Margin is kept clear between the rectangle and the edges of the space.
	Margin int
}

// In panics for an invalid Anchor.
func (p Placement) In(space image.Point) image.Rectangle {
	if err := p.Anchor.Validate(); err != nil {
		panic(err)
	}
	space.X, space.Y = max(space.X, 0), max(space.Y, 0)
	margin := max(p.Margin, 0)
	room := image.Pt(Remaining(space.X, margin, margin), Remaining(space.Y, margin, margin))
	if room.X == 0 || room.Y == 0 {
		return image.Rectangle{}
	}
	size := image.Pt(p.Width, p.Height)
	if size.X <= 0 || size.X > room.X {
		size.X = room.X
	}
	if size.Y <= 0 || size.Y > room.Y {
		size.Y = room.Y
	}
	horizontal, vertical := p.Anchor.alignment()
	at := image.Pt(horizontal.Offset(room.X, size.X), vertical.Offset(room.Y, size.Y)).Add(image.Pt(margin, margin))
	return image.Rect(at.X, at.Y, at.X+size.X, at.Y+size.Y)
}

func (a Anchor) alignment() (horizontal, vertical Align) {
	switch a {
	case TopLeft:
		return Start, Start
	case Top:
		return Center, Start
	case TopRight:
		return End, Start
	case Left:
		return Start, Center
	case Right:
		return End, Center
	case BottomLeft:
		return Start, End
	case Bottom:
		return Center, End
	case BottomRight:
		return End, End
	default:
		return Center, Center
	}
}
