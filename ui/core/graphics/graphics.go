// Package graphics keeps PNG pixel decoding outside terminal transport. Live
// images need reusable handles and erasure; printed images do not. ImageOwner
// binds transmissions to one destination. Sixel encoding is unavailable because
// it would require pixel decoding.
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

// Protocol defaults to None so an unnegotiated destination receives no image
// commands it might print as ordinary text.
type Protocol uint8

const (
	None Protocol = iota
	// Kitty provides the named placements needed for live redraw and erasure.
	Kitty
	// ITerm2 is limited to printed output because placements cannot be named
	// and erased independently.
	ITerm2
	// Sixel is detected but cannot be encoded without pixel decoding.
	Sixel
)

var protocolNames = [...]string{None: "none", Kitty: "kitty", ITerm2: "iterm2", Sixel: "sixel"}

func (p Protocol) String() string { return enum.Name(protocolNames[:], p, "Protocol") }

// Persistence is how long an image must stay addressable after it is drawn.
type Persistence uint8

const (
	// Printed output needs no later erasure, so it is the weaker requirement and
	// the zero value.
	Printed Persistence = iota
	// Live is a region the interface redraws. An image there has to be placeable
	// again on the next frame and removable on the frame after, which takes a
	// protocol that lets an image be named.
	Live
)

// Supports separates live placement from printed output because image support
// without reusable handles cannot safely redraw an interactive region. It answers
// for what this package can write: Sixel is detected, but nothing here encodes it.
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
	// ID must be nonzero: Kitty treats zero as unspecified, which cannot name
	// a transmission for later placement or deletion.
	ID uint32
	// Size is the image's size in pixels, for working out how many cells it should
	// occupy with [Fit].
	Size image.Point
}

// Both Kitty identities must be nonzero; zero means unspecified and cannot
// address the transmission or placement for later removal.
var (
	errImageIdentity     = errors.New("graphics: image identity must be nonzero")
	errPlacementIdentity = errors.New("graphics: placement identity must be nonzero")
)

// Kitty puts lower layers behind non-default cell backgrounds.
const minimumImageLayer = math.MinInt32 / 2

// ImagePlacement is one independently removable placement of transmitted data.
// ID is nonzero and unique among simultaneous placements of the same image.
type ImagePlacement struct {
	Image Image
	ID    uint32
	// Source selects source pixels. Its zero value displays the entire image.
	Source image.Rectangle
}

// Placement names one placement without transmitting or drawing it. It panics
// when id is zero or when the image has no identity of its own.
// Reusing an ID moves that placement; use different IDs to show one image twice.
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

// Paint preserves the cursor and keeps native layers below text but above cell
// backgrounds. The composition owns layer; zero and out-of-range layers are refused
// before writing bytes. Zero cell dimensions retain the protocol's automatic sizing;
// all geometry must fit its unsigned integers. A nonzero source must intersect the image.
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

// Erase removes only this placement, retaining the image for later Paint calls.
func (p ImagePlacement) Erase(w io.Writer) error {
	if err := p.identified(); err != nil {
		return err
	}
	return writeCommand(w, fmt.Appendf(nil, eraseFormat, p.Image.ID, p.ID))
}

// Release destroys transmitted data and all placements. The handle must not be
// painted again after Release; retransmission requires a fresh image identity.
func (i Image) Release(w io.Writer) error {
	if i.ID == 0 {
		return errImageIdentity
	}
	return writeCommand(w, fmt.Appendf(nil, releaseFormat, i.ID))
}

// Fit is the cell box an image of pixels should occupy, keeping its aspect ratio
// and staying inside limit.
//
// cell is the size of one terminal cell in pixels. Nothing sensible can be
// computed without positive image and cell dimensions, so an unusable argument
// gives one cell rather than dividing by zero. Point keeps each two-dimensional
// fact together, so callers cannot silently exchange a width from one coordinate
// space with a height from another.
func Fit(pixels, cell, limit image.Point) image.Point {
	limit.X, limit.Y = max(limit.X, 1), max(limit.Y, 1)
	if pixels.X <= 0 || pixels.Y <= 0 || cell.X <= 0 || cell.Y <= 0 {
		return image.Pt(1, 1)
	}

	natural := image.Pt(ceilDiv(pixels.X, cell.X), ceilDiv(pixels.Y, cell.Y))
	if natural.X <= limit.X && natural.Y <= limit.Y {
		return natural
	}

	// The exact width:height ratio in cells is (pxWidth * cellHeight) :
	// (pxHeight * cellWidth). Rounding before choosing the tighter limit can
	// distort even small pictures. The comparison can involve three full ints.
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

// The binding axis guarantees the quotient fits the other axis's integer limit.
func nearestCellExtent(numerator, denominator *big.Int) int {
	var rounded big.Int
	rounded.Rsh(denominator, 1)
	rounded.Add(&rounded, numerator)
	rounded.Quo(&rounded, denominator)
	return max(int(rounded.Int64()), 1)
}

// Detect chooses the protocol the driven terminal's environment implies. A
// multiplexer drops image commands it was not configured to pass through, so a
// multiplexed session starts with none. A probe's answers refine the result
// through [Protocol.Negotiated].
func Detect(env termenv.Lookup) Protocol {
	if env.Multiplexed() {
		return None
	}
	return terminalProtocol(env.Terminal())
}

// Negotiated resolves probe answers against the protocol measured from the
// environment before acquisition. A known name wins, because remote or
// multiplexed sessions can name a different terminal in their environment;
// sixel is the fallback.
func (p Protocol) Negotiated(name string, sixel bool) Protocol {
	if known := terminalProtocol(termenv.Recognize(name)); known != None {
		return known
	}
	if p == None && sixel {
		return Sixel
	}
	return p
}

// terminalProtocol prefers Kitty where a terminal speaks both protocols,
// because its handles support erasure and live redraw.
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
