// Package graphics encodes PNG images for terminals. It passes the data on without
// decoding pixels, so it cannot write sixel.
package graphics

import (
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"math/big"

	"github.com/Tangerg/oolong/ui/core/termenv"
	"github.com/Tangerg/oolong/ui/internal/enum"
)

// Protocol is how a terminal takes images. The zero value sends none.
type Protocol uint8

const (
	None Protocol = iota
	// Kitty can name a placement, and so move or erase it.
	Kitty
	// ITerm2 cannot name a placement, so it serves printed output only.
	ITerm2
	// Sixel is detected and never written.
	Sixel
)

var protocolNames = [...]string{None: "none", Kitty: "kitty", ITerm2: "iterm2", Sixel: "sixel"}

func (p Protocol) String() string { return enum.Name(protocolNames[:], p, "Protocol") }

// Persistence is how long an image must stay addressable after it is drawn.
type Persistence uint8

const (
	// Printed output is never erased.
	Printed Persistence = iota
	// Live output is redrawn and removed, which takes a protocol that can name a placement.
	Live
)

// Supports reports whether this package can write an image that lasts as long as where
// requires.
func (p Protocol) Supports(where Persistence) bool {
	switch where {
	case Live:
		return p == Kitty
	case Printed:
		return p == Kitty || p == ITerm2
	default:
		return false
	}
}

type Image struct {
	// ID is nonzero: Kitty reads zero as unspecified.
	ID uint32
	// Size is in pixels. [Fit] converts it to cells.
	Size image.Point
}

var (
	errImageIdentity     = errors.New("graphics: image identity must be nonzero")
	errPlacementIdentity = errors.New("graphics: placement identity must be nonzero")
)

// Kitty puts lower layers behind non-default cell backgrounds.
const minimumImageLayer = math.MinInt32 / 2

// ImagePlacement is one visible placement of a transmitted image. Its ID is nonzero and
// unique among the placements of that image.
type ImagePlacement struct {
	Image Image
	ID    uint32
	// Source selects pixels of the image. The zero value is the whole image.
	Source image.Rectangle
}

// Placement names a placement without drawing it. Using an ID again moves that
// placement. It panics when id or the image's own ID is zero.
func (i Image) Placement(id uint32) ImagePlacement {
	placement := ImagePlacement{Image: i, ID: id}
	if err := placement.identified(); err != nil {
		panic(err)
	}
	return placement
}

func (p ImagePlacement) identified() error {
	if p.Image.ID == 0 {
		return errImageIdentity
	}
	if p.ID == 0 {
		return errPlacementIdentity
	}
	return nil
}

func sourceBounds(size image.Point, source image.Rectangle) image.Rectangle {
	bounds := image.Rectangle{Max: size}
	if source == (image.Rectangle{}) {
		return bounds
	}
	return bounds.Intersect(source)
}

// Paint draws into size cells and leaves the cursor where it is. A zero dimension lets
// the terminal choose it. layer is negative, which puts the image below text and above
// cell backgrounds. Nothing is written when an argument is out of range.
func (p ImagePlacement) Paint(w io.Writer, size image.Point, layer int) error {
	if err := p.identified(); err != nil {
		return err
	}
	if layer < minimumImageLayer || layer >= 0 {
		return fmt.Errorf("graphics: native layer %d outside [%d, -1]: %w", layer, minimumImageLayer, errors.ErrUnsupported)
	}
	if !validKittyPoint(size) {
		return fmt.Errorf("graphics: cell dimensions %v outside [0, %d]: %w", size, uint64(math.MaxUint32), errors.ErrUnsupported)
	}
	var crop string
	if p.Source != (image.Rectangle{}) {
		bounds := sourceBounds(p.Image.Size, p.Source)
		if bounds.Empty() {
			return errors.New("graphics: source rectangle contains no image pixels")
		}
		if !validKittyPoint(bounds.Min) || !validKittyPoint(bounds.Size()) {
			return fmt.Errorf("graphics: source rectangle %v exceeds Kitty coordinate range: %w", bounds, errors.ErrUnsupported)
		}
		crop = fmt.Sprintf(cropFormat, bounds.Min.X, bounds.Min.Y, bounds.Dx(), bounds.Dy())
	}
	return writeCommand(w, fmt.Appendf(nil, placeFormat, p.Image.ID, p.ID, crop, size.X, size.Y, layer))
}

func validKittyPoint(point image.Point) bool {
	return point.X >= 0 && point.Y >= 0 && uint64(point.X) <= math.MaxUint32 && uint64(point.Y) <= math.MaxUint32
}

// Erase removes this placement and keeps the image.
func (p ImagePlacement) Erase(w io.Writer) error {
	if err := p.identified(); err != nil {
		return err
	}
	return writeCommand(w, fmt.Appendf(nil, eraseFormat, p.Image.ID, p.ID))
}

// Release deletes the image with all its placements.
func (i Image) Release(w io.Writer) error {
	if i.ID == 0 {
		return errImageIdentity
	}
	return writeCommand(w, fmt.Appendf(nil, releaseFormat, i.ID))
}

// Fit returns the cells an image occupies at its own size, or the largest box within
// limit that keeps its aspect ratio if that is smaller. cell is the size of a cell in
// pixels. The result is one cell when a size is not positive.
func Fit(pixels, cell, limit image.Point) image.Point {
	limit.X, limit.Y = max(limit.X, 1), max(limit.Y, 1)
	if pixels.X <= 0 || pixels.Y <= 0 || cell.X <= 0 || cell.Y <= 0 {
		return image.Pt(1, 1)
	}

	natural := image.Pt(ceilDiv(pixels.X, cell.X), ceilDiv(pixels.Y, cell.Y))
	if natural.X <= limit.X && natural.Y <= limit.Y {
		return natural
	}

	// The ratio in cells is (pixels.X * cell.Y) : (pixels.Y * cell.X). Rounding it before
	// choosing the tighter limit distorts small pictures, and comparing it multiplies three
	// ints.
	var width, height, fromWidth, fromHeight big.Int
	width.Mul(big.NewInt(int64(pixels.X)), big.NewInt(int64(cell.Y)))
	height.Mul(big.NewInt(int64(pixels.Y)), big.NewInt(int64(cell.X)))
	fromWidth.Mul(&height, big.NewInt(int64(limit.X)))
	fromHeight.Mul(&width, big.NewInt(int64(limit.Y)))
	if fromWidth.Cmp(&fromHeight) <= 0 {
		return image.Pt(limit.X, nearestCellExtent(&fromWidth, &width))
	}
	return image.Pt(nearestCellExtent(&fromHeight, &height), limit.Y)
}

func ceilDiv(n, d int) int {
	quotient := n / d
	if n%d != 0 {
		quotient++
	}
	return quotient
}

// The quotient fits an int because the other axis is the binding one.
func nearestCellExtent(numerator, denominator *big.Int) int {
	var rounded big.Int
	rounded.Rsh(denominator, 1)
	rounded.Add(&rounded, numerator)
	rounded.Quo(&rounded, denominator)
	return max(int(rounded.Int64()), 1)
}

// Detect returns the protocol the environment implies. In a multiplexer that is none,
// because one drops image commands unless it was configured to pass them.
func Detect(env termenv.Lookup) Protocol {
	if env.Multiplexed() {
		return None
	}
	return terminalProtocol(env.Terminal())
}

// Negotiated combines the protocol from the environment with the answers of a probe.
// A known terminal name wins, because the environment of a remote or multiplexed
// session can name another terminal. Sixel is the fallback.
func (p Protocol) Negotiated(name string, sixel bool) Protocol {
	if known := terminalProtocol(termenv.Recognize(name)); known != None {
		return known
	}
	if p == None && sixel {
		return Sixel
	}
	return p
}

// Some terminals speak both protocols. Kitty can also erase and redraw.
func terminalProtocol(terminal termenv.Terminal) Protocol {
	switch terminal {
	case termenv.Kitty, termenv.Ghostty, termenv.WezTerm, termenv.Warp:
		return Kitty
	case termenv.ITerm2, termenv.Mintty:
		return ITerm2
	default:
		return None
	}
}
