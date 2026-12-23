// Package grid draws styled cells and encodes them for the terminal. [Screen] draws
// the whole screen, and [Inline] a block below the scrollback. Rectangles are
// half-open, as in package image.
package grid

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/Tangerg/oolong/ui/core/layout"
)

// MaxTerminalCells is the largest terminal that [ValidateTerminalSize] accepts. A
// [Surface] can be larger.
const MaxTerminalCells = 1 << 18

var ErrInvalidTerminalSize = errors.New("grid: invalid terminal size")

// terminalSizeError is comparable, so that a caller can tell a repeated refusal from
// a new one.
type terminalSizeError struct{ width, height int }

func (e terminalSizeError) Error() string {
	return fmt.Sprintf("%v: %dx%d (need positive dimensions and at most %d cells)", ErrInvalidTerminalSize, e.width, e.height, MaxTerminalCells)
}

func (terminalSizeError) Unwrap() error { return ErrInvalidTerminalSize }

// ValidateTerminalSize requires positive dimensions and at most [MaxTerminalCells].
func ValidateTerminalSize(width, height int) error {
	if width <= 0 || height <= 0 || width > MaxTerminalCells/height {
		return terminalSizeError{width, height}
	}
	return nil
}

// Area is the rectangle of size w×h at (x, y); [image.Rect] takes two corners
// instead. A negative size is empty, and an end that overflows saturates.
func Area(x, y, w, h int) image.Rectangle {
	w, h = max(w, 0), max(h, 0)
	return image.Rectangle{
		Min: image.Pt(x, y),
		Max: image.Pt(layout.Translate(x, w), layout.Translate(y, h)),
	}
}

func translatePoint(point, by image.Point) image.Point {
	return image.Pt(layout.Translate(point.X, by.X), layout.Translate(point.Y, by.Y))
}

func translateRect(rect image.Rectangle, by image.Point) image.Rectangle {
	return image.Rectangle{Min: translatePoint(rect.Min, by), Max: translatePoint(rect.Max, by)}
}

func untranslateRect(rect image.Rectangle, by image.Point) image.Rectangle {
	return image.Rectangle{
		Min: image.Pt(layout.Relative(rect.Min.X, by.X), layout.Relative(rect.Min.Y, by.Y)),
		Max: image.Pt(layout.Relative(rect.Max.X, by.X), layout.Relative(rect.Max.Y, by.Y)),
	}
}

func rectangleSize(rect image.Rectangle) image.Point {
	return image.Pt(coordinateExtent(rect.Min.X, rect.Max.X), coordinateExtent(rect.Min.Y, rect.Max.Y))
}

func coordinateExtent(from, to int) int {
	if to <= from {
		return 0
	}
	extent := uint(to) - uint(from)
	if extent > uint(math.MaxInt) {
		return math.MaxInt
	}
	return int(extent)
}

// span links the cells of one atom. A head holds how many columns follow it, and a
// continuation the negative distance back to its head. A flag for wide cells would
// not do: a grapheme with a spacing mark can take more than two columns.
type span int32

func (s span) width() int { return max(int(s), -1) + 1 }

// Cell is one column of a row. Only a [View] changes its content, so the width
// always fits it. A copied row may change Style and Link. The zero value is a blank.
type Cell struct {
	content string
	Style   Style
	span    span
	// Link is an OSC 8 target.
	Link string
}

// Content is empty for a blank and for a continuation. [Cell.Width] tells them
// apart.
func (c Cell) Content() string { return c.content }

// Width is how many columns the atom takes at its head, zero for a continuation and
// one for a blank.
func (c Cell) Width() int { return c.span.width() }

func (c Cell) Blank() bool { return c.content == "" && c.span >= 0 }
