package grid

import (
	"cmp"
	"hash/fnv"
	"image"
	"io"
	"slices"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/internal/grapheme"
)

const (
	sgrReset = ansi.CSI + "0" + string(ansi.SGR)

	// atomBoundary keeps an atom from joining the one before it. A change of style does
	// not end a grapheme, but moving the cursor back and forth does.
	atomBoundary = ansi.CSI + string(ansi.CUB) + ansi.CSI + string(ansi.CUF)
)

var (
	osc8Close = ansi.OSCPrefix(ansi.OSCHyperlink) + ";" + ansi.ST
	// osc8Named is followed by the link's id; see [appendLinkOpen].
	osc8Named = ansi.OSCPrefix(ansi.OSCHyperlink) + "id="

	beginSync = ansi.ModeSynchronizedOutput.Set()
	endSync   = ansi.ModeSynchronizedOutput.Reset()

	showCursor = ansi.ModeCursorVisible.Set()
	hideCursor = ansi.ModeCursorVisible.Reset()
	wrapOn     = ansi.ModeAutoWrap.Set()
	wrapOff    = ansi.ModeAutoWrap.Reset()
)

func synchronized(body []byte) []byte {
	if len(body) == 0 {
		return nil
	}
	payload := make([]byte, 0, len(beginSync)+len(body)+len(endSync))
	payload = append(payload, beginSync...)
	payload = append(payload, body...)
	return append(payload, endSync...)
}

type painter struct {
	out   []byte
	depth Depth
	wire  wireState
}

// wireState is what the terminal holds after out, as far as the encoder knows.
type wireState struct {
	// style is what sourceStyle became at the terminal's depth. Comparing sourceStyle
	// saves reducing the same style again for every cell.
	sourceStyle Style
	style       wireStyle
	link        string
	// previous is the last atom of a text run. Moving the cursor ends the run; SGR and
	// OSC do not.
	previous string
	at       image.Point
	known    bool
	begun    bool
}

func (p *painter) restart(depth Depth) {
	*p = painter{out: p.out[:0], depth: depth}
}

// Another program may have changed the terminal's style since the last frame.
func (p *painter) begin() {
	if p.wire.begun {
		return
	}
	p.out = append(p.out, osc8Close...)
	p.out = append(p.out, sgrReset...)
	p.wire = wireState{begun: true}
}

func (p *painter) end() {
	if !p.wire.begun {
		return
	}
	p.closeLink()
	p.out = append(p.out, sgrReset...)
	p.wire.sourceStyle = Style{}
	p.wire.style = wireStyle{}
}

// forcePos is for sequences that leave the cursor in a place that differs between
// terminals, such as a change of the scrolling region.
func (p *painter) forcePos() { p.wire.known = false }

func (p *painter) moveToPoint(at image.Point) { p.moveTo(at.X, at.Y) }

func (p *painter) moveTo(x, y int) {
	if p.wire.known && p.wire.at.X == x && p.wire.at.Y == y {
		return
	}
	p.out = ansi.AppendCSI(p.out, ansi.CUP, y+1, x+1)
	p.wire.at = image.Pt(x, y)
	p.wire.known = true
	p.wire.previous = ""
}

// cell expects the cursor at the atom's head.
func (p *painter) cell(c *Cell, width int) {
	p.run(c.content, len(c.content), width, c.Style, c.Link)
}

// run writes atoms of one size and appearance that the terminal will not join. Empty
// content stands for blanks.
func (p *painter) run(content string, atomSize, columns int, style Style, link string) {
	// One byte is printable ASCII, which never joins.
	previous := p.wire.previous
	if (len(previous) > 1 || atomSize > 1) && grapheme.Joins(previous, cmp.Or(content[:atomSize], " ")) {
		p.out = append(p.out, atomBoundary...)
	}
	if style != p.wire.sourceStyle {
		p.wire.sourceStyle = style
		next := styleOnWire(style, p.depth)
		if next != p.wire.style {
			p.appendStyle(next)
		}
	}
	p.appendLink(link)
	switch len(content) {
	case 0:
		for range columns {
			p.out = append(p.out, ' ')
		}
		p.wire.previous = " "
	case 1:
		p.out = append(p.out, content[0])
		p.wire.previous = content
	default:
		p.out = append(p.out, content...)
		p.wire.previous = content[len(content)-atomSize:]
	}
	p.wire.at.X += columns
}

// Terminals disagree on how to reset one attribute, so a change resets them all.
func (p *painter) appendStyle(next wireStyle) {
	p.wire.style = next
	if next == (wireStyle{}) {
		p.out = append(p.out, sgrReset...)
		return
	}
	params := make([]int, 0, maxSGRParams)
	params = append(params, ansi.SGRReset)
	for _, a := range attrCodes {
		if next.attr.Has(a.attr) {
			params = append(params, a.code)
		}
	}
	params = foregroundLayer.append(params, next.fg)
	params = backgroundLayer.append(params, next.bg)
	p.out = ansi.AppendCSI(p.out, ansi.SGR, params...)
}

const (
	// truecolorParams counts the layer's code, the color mode and three channels.
	truecolorParams = 5
	maxSGRParams    = 1 + len(attrCodes) + 2*truecolorParams
)

// wireStyle is a style as one depth sends it. Two RGB values can become one palette
// index; equal wire styles need no new SGR.
type wireStyle struct {
	fg, bg wireColor
	attr   Attr
}

type wireColor struct {
	kind  wireColorKind
	rgb   RGB
	index uint8
}

type wireColorKind uint8

const (
	defaultWireColor wireColorKind = iota
	truecolorWireColor
	indexed256WireColor
	indexed16WireColor
)

func styleOnWire(style Style, depth Depth) wireStyle {
	return wireStyle{
		fg:   colorOnWire(style.FG, depth),
		bg:   colorOnWire(style.BG, depth),
		attr: attrsOnWire(style.Attr),
	}
}

func attrsOnWire(attr Attr) Attr {
	var supported Attr
	for _, code := range attrCodes {
		supported |= attr & code.attr
	}
	return supported
}

func colorOnWire(color Color, depth Depth) wireColor {
	if color.Default() || depth == NoColor {
		return wireColor{}
	}
	if index, ok := color.Palette(); ok {
		return paletteOnWire(index, depth)
	}
	switch depth {
	case Depth16:
		return wireColor{kind: indexed16WireColor, index: color.rgb.Index16()}
	case Depth256:
		return wireColor{kind: indexed256WireColor, index: color.rgb.Index256()}
	default:
		return wireColor{kind: truecolorWireColor, rgb: color.rgb}
	}
}

// paletteOnWire keeps the index wherever the depth has it, so the theme decides the
// color. Only a 16-color terminal gets an approximation, for entries past 15.
func paletteOnWire(index uint8, depth Depth) wireColor {
	switch {
	case index < cubeStart:
		return wireColor{kind: indexed16WireColor, index: index}
	case depth == Depth16:
		return wireColor{kind: indexed16WireColor, index: PaletteRGB(index).Index16()}
	default:
		return wireColor{kind: indexed256WireColor, index: index}
	}
}

// colorLayer holds the first SGR code of the standard and of the bright colors, and
// the code that introduces an extended color.
type colorLayer struct{ standard, bright, extended int }

var (
	foregroundLayer = colorLayer{standard: ansi.SGRForegroundFirst, bright: ansi.SGRBrightForegroundFirst, extended: ansi.SGRForeground}
	backgroundLayer = colorLayer{standard: ansi.SGRBackgroundFirst, bright: ansi.SGRBrightBackgroundFirst, extended: ansi.SGRBackground}
)

func (layer colorLayer) append(params []int, color wireColor) []int {
	switch color.kind {
	case indexed16WireColor:
		first := layer.standard
		if color.index >= ansi.ColorsPerIntensity {
			first = layer.bright
		}
		return append(params, first+int(color.index%ansi.ColorsPerIntensity))
	case indexed256WireColor:
		return append(params, layer.extended, ansi.SGRColorIndexed, int(color.index))
	case truecolorWireColor:
		return append(params, layer.extended, ansi.SGRColorRGB, int(color.rgb.R), int(color.rgb.G), int(color.rgb.B))
	default:
		return params
	}
}

func (p *painter) appendLink(target string) {
	if target == p.wire.link {
		return
	}
	if p.wire.link != "" {
		p.out = append(p.out, osc8Close...)
	}
	p.wire.link = ""
	if LinkTarget(target) == "" {
		return
	}
	p.out = appendLinkOpen(p.out, target)
	p.wire.link = target
}

// appendLinkOpen opens a target that [LinkTarget] accepted. OSC 8 allows only
// printable ASCII in a URI, so other bytes are percent-encoded, as RFC 3987 maps an
// IRI to a URI. The id makes all cells with one target one link: without it VTE and
// tmux give every OSC 8 an identity, and a link drawn in parts highlights in parts.
func appendLinkOpen(out []byte, target string) []byte {
	const hex = "0123456789ABCDEF"
	id := fnv.New64a()
	_, _ = io.WriteString(id, target) // A hash never fails to write.
	out = append(out, osc8Named...)
	out = strconv.AppendUint(out, id.Sum64(), 36)
	out = append(out, ';')
	for i := range len(target) {
		if c := target[i]; c > ' ' && c < ansi.Delete {
			out = append(out, c)
		} else {
			out = append(out, '%', hex[c>>4], hex[c&0xf])
		}
	}
	return append(out, ansi.ST...)
}

func (p *painter) closeLink() { p.appendLink("") }

func (p *painter) paint(s *Surface, y0, y1 int, dirty func(i, width int) bool) {
	for y := max(y0, 0); y < min(y1, s.h); y++ {
		row := s.row(y)
		repairTo := 0
		for x := 0; x < len(row); {
			head := &row[x]
			width := head.Width()
			if x < repairTo || dirty(y*s.w+x, width) {
				p.begin()
				p.moveTo(x, y)
				if extent := splitColumns(head.content, width); extent > 0 {
					repairTo = max(repairTo, x+extent)
					p.paintCluster(head, width, x+extent > len(row))
				} else {
					p.cell(head, width)
				}
			}
			x += width
		}
	}
}

// splitColumns returns how many columns cluster may take on a terminal with another
// width table, or zero if that cannot differ. Such a terminal may print each code
// point by itself, at most two columns wide.
func splitColumns(cluster string, width int) int {
	if len(cluster) <= 1 {
		return 0
	}
	first, size := utf8.DecodeRuneInString(cluster)
	if size < len(cluster) {
		return 2 * utf8.RuneCountInString(cluster)
	}
	if width > 1 && unicode.IsSymbol(first) {
		return width
	}
	return 0
}

func (p *painter) paintCluster(head *Cell, width int, crossesMargin bool) {
	// The terminal may draw the glyph narrower, so fill the background first.
	if width > 1 {
		at := p.wire.at
		p.run("", 0, width, head.Style, head.Link)
		p.moveToPoint(at)
	}
	if crossesMargin {
		p.out = append(p.out, wrapOff...)
	}
	p.cell(head, width)
	if crossesMargin {
		p.out = append(p.out, wrapOn...)
	}
	p.forcePos()
}

func changedAgainst(prev, next *Surface) func(i, width int) bool {
	return func(i, width int) bool {
		return !slices.Equal(next.cells[i:i+width], prev.cells[i:i+width])
	}
}

func changedAgainstBlank(next *Surface) func(i, width int) bool {
	return func(i, width int) bool {
		for offset := range width {
			if next.cells[i+offset] != (Cell{}) {
				return true
			}
		}
		return false
	}
}

func everything(int, int) bool { return true }

var attrCodes = [...]struct {
	attr Attr
	code int
}{
	{Bold, ansi.SGRBold},
	{Dim, ansi.SGRFaint},
	{Italic, ansi.SGRItalic},
	{Underline, ansi.SGRUnderline},
	{Reverse, ansi.SGRReverse},
	{Strike, ansi.SGRStrike},
}

// LinkTarget returns target unchanged, or an empty string if it holds control
// characters or invalid UTF-8. Stripping those could name another address. Other text
// is accepted, and percent-encoded when it is written.
func LinkTarget(target string) string {
	if !utf8.ValidString(target) {
		return ""
	}
	for _, r := range target {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return target
}

// EncodeRow encodes one row to be written where the cursor is; it uses no absolute
// position. The caller has to have moved the cursor there, so that the first atom
// cannot join earlier text, and the row must fit the terminal's width. Links are
// closed and the style is reset at the end. An atom that is cut off becomes styled
// blanks. An invalid depth panics.
func EncodeRow(cells []Cell, depth Depth) string {
	if err := depth.Validate(); err != nil {
		panic(err)
	}
	p := painter{depth: depth}
	p.begin()
	// The caller may have cut the slice inside an atom.
	for cells = trimBlankTail(cells); len(cells) > 0; {
		head := &cells[0]
		width := 1
		for width < min(head.Width(), len(cells)) && cells[width].span == span(-width) {
			width++
		}
		if width == head.Width() {
			p.cell(head, width)
		} else {
			p.cell(&Cell{Style: head.Style}, width)
		}
		cells = cells[width:]
	}
	p.end()
	return string(p.out)
}

// appendTo expects the default style and no open link.
func (row cellRow) appendTo(out []byte, depth Depth) []byte {
	p := painter{out: out, depth: depth}
	for x := 0; x < len(row); {
		head := &row[x]
		width := head.Width()
		p.cell(head, width)
		x += width
	}
	return p.endRow()
}

func (p *painter) endRow() []byte {
	p.closeLink()
	if p.wire.style != (wireStyle{}) {
		p.out = append(p.out, sgrReset...)
	}
	return p.out
}

// trimBlankTail drops trailing default blanks, which could wrap the cursor at the
// margin.
func trimBlankTail(cells []Cell) []Cell {
	end := len(cells)
	for end > 0 && cells[end-1] == (Cell{}) {
		end--
	}
	return cells[:end]
}

// scroll resets the style first, because a terminal fills the new rows with the
// current background.
func (p *painter) scroll(next *Surface, shift verticalShift) {
	p.begin()
	region := shift.top != 0 || shift.bottom != next.h
	if region {
		p.setScrollRegion(shift.top, shift.bottom)
	}
	if shift.delta > 0 {
		p.out = ansi.AppendCSI(p.out, ansi.SU, shift.delta)
	} else {
		p.out = ansi.AppendCSI(p.out, ansi.SD, -shift.delta)
	}
	if region {
		// Terminals differ in where a change of margins leaves the cursor, so every later
		// write positions absolutely.
		p.dropScrollRegion()
	}
	p.forcePos()

	y0, y1 := shift.exposed()
	p.paint(next, y0, y1, changedAgainstBlank(next))
}

func (p *painter) setScrollRegion(top, bottom int) {
	p.out = ansi.AppendCSI(p.out, ansi.DECSTBM, top+1, bottom)
}

func (p *painter) dropScrollRegion() { p.out = ansi.AppendCSI(p.out, ansi.DECSTBM) }
