package grid

import (
	"errors"
	"fmt"
	"math"
)

type RGB struct{ R, G, B uint8 }

// Blend mixes over into c. Opacity is clamped to [0, 1], and NaN panics.
func (c RGB) Blend(over RGB, opacity float64) RGB {
	return c.mix(over, normalizedOpacity(opacity))
}

// mix expects an opacity in [0, 1].
func (c RGB) mix(over RGB, opacity float64) RGB {
	lerp := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a) + (float64(b)-float64(a))*opacity))
	}
	return RGB{lerp(c.R, over.R), lerp(c.G, over.G), lerp(c.B, over.B)}
}

func normalizedOpacity(opacity float64) float64 {
	if math.IsNaN(opacity) {
		panic("grid: opacity is NaN")
	}
	return min(max(opacity, 0), 1)
}

// Color is the terminal's default color, a palette entry or an RGB value. The zero
// value is the default. A palette entry is sent as its index, so the user's theme
// decides how it looks.
type Color struct {
	kind  colorKind
	index uint8
	rgb   RGB
}

type colorKind uint8

const (
	defaultColor colorKind = iota
	paletteColor
	rgbColor
)

func RGBColor(r, g, b uint8) Color { return Color{kind: rgbColor, rgb: RGB{r, g, b}} }

// PaletteColor is an entry of xterm's 256-color palette, whose first sixteen are
// the ANSI colors.
func PaletteColor(index uint8) Color { return Color{kind: paletteColor, index: index} }

func (c Color) Default() bool { return c.kind == defaultColor }

// Palette returns the index of a palette color. ok is false for any other color.
func (c Color) Palette() (index uint8, ok bool) { return c.index, c.kind == paletteColor }

// RGB returns the color's components. For a palette entry they are xterm's
// defaults, which a theme can change. For the terminal's default color they mean
// nothing.
func (c Color) RGB() RGB {
	if c.kind == paletteColor {
		return PaletteRGB(c.index)
	}
	return c.rgb
}

// Blend returns c unchanged if either color is the terminal's default, which has no
// known value; [Ground.Resolve] replaces it. NaN opacity panics.
func (c Color) Blend(over Color, opacity float64) Color {
	return c.mix(over, normalizedOpacity(opacity))
}

func (c Color) mix(over Color, opacity float64) Color {
	if c.Default() || over.Default() {
		return c
	}
	blended := c.RGB().mix(over.RGB(), opacity)
	return RGBColor(blended.R, blended.G, blended.B)
}

// Depth is how much color a terminal shows. It matters only when cells are encoded.
// RGB values are then approximated, and a palette entry keeps its index wherever
// the depth has one.
type Depth uint8

const (
	// Auto leaves the choice to the host. Encoding treats it as TrueColor.
	Auto Depth = iota
	TrueColor
	Depth256
	Depth16
	// NoColor drops colors and keeps attributes.
	NoColor
)

var ErrInvalidDepth = errors.New("grid: invalid color depth")

func (d Depth) Validate() error {
	if d > NoColor {
		return fmt.Errorf("%w: %d", ErrInvalidDepth, d)
	}
	return nil
}

// cube holds the channel values of the 6×6×6 cube, entries 16 to 231 of the xterm
// palette.
var cube = [...]uint8{0, 95, 135, 175, 215, 255}

// ansi16 holds xterm's defaults. Themes change them.
var ansi16 = [...]RGB{
	{0, 0, 0},
	{128, 0, 0},
	{0, 128, 0},
	{128, 128, 0},
	{0, 0, 128},
	{128, 0, 128},
	{0, 128, 128},
	{192, 192, 192},
	{128, 128, 128},
	{255, 0, 0},
	{0, 255, 0},
	{255, 255, 0},
	{0, 0, 255},
	{255, 0, 255},
	{0, 255, 255},
	{255, 255, 255},
}

const (
	paletteSize     = 256
	cubeStart       = uint8(len(ansi16))
	cubeRowStride   = uint8(len(cube))
	cubePlaneStride = cubeRowStride * cubeRowStride
	grayRampStart   = cubeStart + cubePlaneStride*cubeRowStride
	grayRampFirst   = 8
	grayRampStep    = 10
	grayRampLast    = paletteSize - int(grayRampStart) - 1
)

// PaletteRGB returns xterm's default for a palette entry. A theme can change the
// first sixteen.
func PaletteRGB(index uint8) RGB {
	switch {
	case index < cubeStart:
		return ansi16[index]
	case index < grayRampStart:
		n := index - cubeStart
		return RGB{cube[n/cubePlaneStride], cube[(n%cubePlaneStride)/cubeRowStride], cube[n%cubeRowStride]}
	default:
		v := grayRampFirst + (index-grayRampStart)*grayRampStep
		return RGB{v, v, v}
	}
}

func nearestCube(v uint8) uint8 {
	best, bestDist := 0, diff(v, cube[0])
	for i := 1; i < len(cube); i++ {
		if d := diff(v, cube[i]); d < bestDist {
			best, bestDist = i, d
		}
	}
	return uint8(best)
}

func clampStep(n int) uint8 {
	switch {
	case n <= 0:
		return 0
	case n >= grayRampLast:
		return uint8(grayRampLast)
	default:
		return uint8(n)
	}
}

func diff(a, b uint8) int {
	if a > b {
		return int(a) - int(b)
	}
	return int(b) - int(a)
}

// distance is squared, which is enough to compare two.
func distance(a, b RGB) int {
	dr, dg, db := diff(a.R, b.R), diff(a.G, b.G), diff(a.B, b.B)
	return dr*dr + dg*dg + db*db
}

// Index256 returns the closest entry of the color cube or the gray ramp. It never
// returns one of the sixteen ANSI colors, because a theme can change them.
func (c RGB) Index256() uint8 {
	r, g, b := nearestCube(c.R), nearestCube(c.G), nearestCube(c.B)
	best := cubeStart + cubePlaneStride*r + cubeRowStride*g + b
	bestDist := distance(c, RGB{cube[r], cube[g], cube[b]})

	// The ramp runs 8, 18, 28 … 238, so rounding finds the closest step.
	lum := (int(c.R) + int(c.G) + int(c.B)) / 3
	step := clampStep((lum - grayRampFirst + grayRampStep/2) / grayRampStep)

	grey := grayRampFirst + step*grayRampStep
	if d := distance(c, RGB{grey, grey, grey}); d < bestDist {
		return grayRampStart + step
	}
	return best
}

// Dark weighs the channels by how bright they look: green counts more than blue.
func (c RGB) Dark() bool {
	return lumaRed*int(c.R)+lumaGreen*int(c.G)+lumaBlue*int(c.B) < midBrightness*(lumaRed+lumaGreen+lumaBlue)
}

// The weights are Rec. 601 luma, in thousandths.
const (
	lumaRed       = 299
	lumaGreen     = 587
	lumaBlue      = 114
	midBrightness = (math.MaxUint8 + 1) / 2
)

func (c RGB) Index16() uint8 {
	best, bestDist := uint8(0), distance(c, ansi16[0])
	for i := 1; i < len(ansi16); i++ {
		if d := distance(c, ansi16[i]); d < bestDist {
			best, bestDist = uint8(i), d
		}
	}
	return best
}
