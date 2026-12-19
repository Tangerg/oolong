// Package grid owns styled grapheme cells, clipped [View]s and terminal frame
// encoding. [Screen] uses absolute screen geometry; [Inline] uses a relative block
// and terminal scrollback. Higher layers draw cells rather than escape sequences.
// Geometry uses standard half-open image rectangles.
package grid

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/Tangerg/oolong/ui/core/layout"
)

// MaxTerminalCells bounds a physical terminal's reported geometry before its
// cell stores are allocated. It does not limit independently owned surfaces.
const MaxTerminalCells = 1 << 18

var ErrInvalidTerminalSize = errors.New("grid: invalid terminal size")

// The dimensions identify a refusal. Retrying unchanged geometry must not
// publish a fresh error to every observer of a retained item.
type terminalSizeError struct{ width, height int }

func (e terminalSizeError) Error() string {
	return fmt.Sprintf("%v: %dx%d (need positive dimensions and at most %d cells)", ErrInvalidTerminalSize, e.width, e.height, MaxTerminalCells)
}

func (terminalSizeError) Unwrap() error { return ErrInvalidTerminalSize }

// ValidateTerminalSize reports whether the reported dimensions can safely back a
// terminal screen. Hosts and screen assertion models share this admission rule.
func ValidateTerminalSize(width, height int) error {
	if width <= 0 || height <= 0 || width > MaxTerminalCells/height {
		return terminalSizeError{width, height}
	}
	return nil
}

// Area names origin-and-size geometry separately from image.Rect's two-corner
// geometry, because their identical argument types cannot catch a mix-up. The
// rectangle is half-open; negative sizes collapse and overflowing ends saturate.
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

// span describes one display atom. Zero is an ordinary one-column cell, a
// positive value counts additional columns after the head, and a negative value is
// a continuation cell's distance back to that head.
//
// It is unexported so an atom cannot be split from outside the package. Unicode
// grapheme boundaries and terminal columns are related but not identical: a
// grapheme containing a spacing modifier can occupy more than two columns, so a
// head/trail pair is not a sufficient storage model. An atom is never wider
// than its row, and no row that wide fits in memory, so 32 bits always suffice;
// they also fit beside Style in the cell's padding.
type span int32

func (s span) width() int { return max(int(s), -1) + 1 }

// Cell content changes only through View so an atom's measured width and
// continuation cells cannot diverge. Copied rows may change Style and Link
// without changing geometry. The zero value is a valid blank single-column cell.
type Cell struct {
	content string
	Style   Style
	span    span
	// Link is an OSC 8 hyperlink target. It is cell metadata rather than part of
	// Style because a hyperlink has its own open/close protocol on the wire,
	// while everything in Style is one SGR parameter list.
	Link string
}

// Content is empty for blanks and continuations. Inspect Width for coordinates:
// concatenating text alone cannot preserve independently placed atom boundaries.
func (c Cell) Content() string { return c.content }

// Width is how many columns the cell occupies: the complete display width on an
// atom's head, zero on a continuation cell, and one otherwise.
func (c Cell) Width() int { return c.span.width() }

func (c Cell) Blank() bool { return c.content == "" && c.span >= 0 }
