package grid

import (
	"errors"
	"fmt"
	"image"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/internal/known"
)

type CursorShape uint8

const (
	// CursorReset asks for the terminal's default, on xterm a blinking block. It is not
	// the shape the user configured. Blink is ignored.
	CursorReset CursorShape = iota
	CursorBlock
	CursorUnderline
	CursorBar
)

var ErrInvalidCursorShape = errors.New("grid: invalid cursor shape")

func (s CursorShape) Validate() error {
	if s > CursorBar {
		return fmt.Errorf("%w: %d", ErrInvalidCursorShape, s)
	}
	return nil
}

// CursorStyle is how the terminal's cursor looks. The zero value resets it. Blink
// applies to every shape except CursorReset.
type CursorStyle struct {
	Shape CursorShape
	Blink bool
}

// Sequence returns the DECSCUSR sequence. An invalid Shape panics.
func (s CursorStyle) Sequence() string { return s.selector().Sequence() }

func (s CursorStyle) selector() ansi.CursorStyle {
	blinking := func(blinking, steady ansi.CursorStyle) ansi.CursorStyle {
		if s.Blink {
			return blinking
		}
		return steady
	}
	switch s.Shape {
	case CursorReset:
		return ansi.CursorReset
	case CursorBlock:
		return blinking(ansi.CursorBlinkingBlock, ansi.CursorSteadyBlock)
	case CursorUnderline:
		return blinking(ansi.CursorBlinkingUnderline, ansi.CursorSteadyUnderline)
	case CursorBar:
		return blinking(ansi.CursorBlinkingBar, ansi.CursorSteadyBar)
	}
	panic(ErrInvalidCursorShape)
}

func (s CursorStyle) normalized() CursorStyle {
	if err := s.Shape.Validate(); err != nil {
		panic(err)
	}
	if s.Shape == CursorReset {
		s.Blink = false
	}
	return s
}

type Cursor struct {
	Visible bool
	Pos     image.Point
	Style   CursorStyle
}

// cursorBelief is what the terminal was last told about its cursor. Sending an
// unchanged property again can restart the blink.
type cursorBelief struct {
	visible known.Value[bool]
	style   known.Value[CursorStyle]
}

func (b *cursorBelief) forget() { *b = cursorBelief{} }

func (b *cursorBelief) showing() bool { return known.Is(b.visible, true) }

func (b *cursorBelief) differs(next Cursor) bool {
	return !known.Is(b.visible, next.Visible) || next.Visible && !known.Is(b.style, next.Style)
}

func (b *cursorBelief) appendStyle(out []byte, style CursorStyle) []byte {
	if known.Is(b.style, style) {
		return out
	}
	b.style = known.Of(style)
	return append(out, style.Sequence()...)
}

// appendVisibility comes after the cursor is positioned, so that it never appears
// at the old place.
func (b *cursorBelief) appendVisibility(out []byte, visible bool) []byte {
	if known.Is(b.visible, visible) {
		return out
	}
	b.visible = known.Of(visible)
	if visible {
		return append(out, showCursor...)
	}
	return append(out, hideCursor...)
}
