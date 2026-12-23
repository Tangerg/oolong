package text

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/grid"
)

// DecoderConfig limits every line, however reads split it. Zero means no limit. The bytes of
// a line include the targets of its links.
type DecoderConfig struct {
	Base         grid.Style
	MaxLineBytes int
	MaxLineSpans int
}

var ErrLineLimit = errors.New("text: decoded line limit exceeded")

// Decoder turns command output into styled lines, whatever chunks it arrives in. It keeps
// styles and links and drops every other escape sequence. Named and indexed colors stay
// palette entries, so they follow the user's theme. A Decoder belongs to one goroutine and
// must not be copied after first use.
//
// Text after a carriage return replaces the open line as a whole, because the sequences
// that erase its end are dropped. The return takes effect with that text, so CRLF ends a
// line wherever a read splits it, and a final return leaves its line visible.
type Decoder struct {
	// Base is the style of text without SGR. A change applies to later text.
	Base grid.Style

	state rendition
	link  string
	scan  ansi.Scanner
	line  Line
	// tail is the text of the last span, the only one that can grow. Its earlier strings stay
	// valid when it does.
	tail strings.Builder

	maxLineBytes int
	maxLineSpans int
	lineBytes    int
	// returned holds a carriage return until text arrives that replaces the line.
	returned bool
	failure  error
}

func NewDecoder(cfg DecoderConfig) (*Decoder, error) {
	if cfg.MaxLineBytes < 0 || cfg.MaxLineSpans < 0 {
		return nil, errors.New("text: decoder limits must not be negative")
	}
	return &Decoder{Base: cfg.Base, maxLineBytes: cfg.MaxLineBytes, maxLineSpans: cfg.MaxLineSpans}, nil
}

// Feed returns the lines that chunk completes, also when it fails because a line exceeds a
// limit. The open line then keeps what fitted, the rest of chunk is dropped, and every
// further Feed fails until Reset.
func (d *Decoder) Feed(chunk string) ([]Line, error) {
	if d.failure != nil || chunk == "" {
		return nil, d.failure
	}
	var lines []Line
	// The scanner skips an overlong sequence. Only a limit of this decoder stops it.
	_ = d.scan.Feed(chunk, func(piece ansi.Piece) error {
		completed, err := d.piece(piece)
		lines = append(lines, completed...)
		d.failure = err
		return err
	})
	return lines, d.failure
}

// Open returns a copy of the unfinished line.
func (d *Decoder) Open() Line { return slices.Clone(d.line) }

// Flush ends the stream and returns the last line. An incomplete escape sequence is
// dropped. If Flush fails, the line stays in Open until Reset.
func (d *Decoder) Flush() ([]Line, error) {
	if pending := d.scan.Pending(); d.failure == nil && pending != "" && pending[0] != ansi.Escape {
		d.failure = d.append(pending)
	}
	d.scan.Reset()
	if d.failure != nil || len(d.line) == 0 {
		return nil, d.failure
	}
	return []Line{d.takeLine()}, nil
}

// Reset starts a new stream.
func (d *Decoder) Reset() {
	d.state = rendition{}
	d.link = ""
	d.scan.Reset()
	d.takeLine()
	d.failure = nil
}

// Decode decodes complete output. A [Decoder] takes it in parts.
func Decode(s string, base grid.Style) []Line {
	d := Decoder{Base: base}
	// Without limits a decoder cannot fail.
	lines, _ := d.Feed(s)
	tail, _ := d.Flush()
	return append(lines, tail...)
}

func (d *Decoder) piece(p ansi.Piece) ([]Line, error) {
	switch p.Kind {
	case ansi.Plain:
		return d.write(p.Raw)
	case ansi.Control:
		if p.Final == byte(ansi.SGR) && p.Intermediates == "" {
			// A private sequence can also end in m, such as xterm's modifyOtherKeys, CSI > Ps m.
			// It is not a style.
			if params := ansi.Parse(p.Parameters); params.Marker() == 0 {
				d.sgr(params)
			}
		}
	case ansi.String:
		if command, params, ok := p.OSC(); ok && command == ansi.OSCHyperlink {
			return nil, d.hyperlink(params)
		}
	case ansi.Other, ansi.Malformed:
	}
	return nil, nil
}

// Only the target is kept. The parameters of a link belong to its terminal.
func (d *Decoder) hyperlink(params string) error {
	_, target, found := strings.Cut(params, ";")
	if !found {
		return nil
	}
	target = grid.LinkTarget(target)
	if n := len(d.line); n > 0 && d.line[n-1].Link == target {
		d.link = d.line[n-1].Link
		return nil
	}
	if d.maxLineBytes > 0 && len(target) > d.maxLineBytes-d.lineBytes {
		return d.byteLimitError()
	}
	if target != d.link {
		// A clone does not keep the whole chunk.
		d.link = strings.Clone(target)
	}
	return nil
}

func (d *Decoder) write(s string) ([]Line, error) {
	var lines []Line
	for {
		before, after, found := strings.Cut(s, "\n")
		if err := d.writeLine(before); err != nil {
			return lines, err
		}
		if !found {
			return lines, nil
		}
		lines = append(lines, d.takeLine())
		s = after
	}
}

func (d *Decoder) writeLine(s string) error {
	for {
		before, after, returned := strings.Cut(s, "\r")
		if err := d.append(before); err != nil {
			return err
		}
		if !returned {
			return nil
		}
		d.returned = true
		s = after
	}
}

// The chunks must not show in the spans.
func (d *Decoder) append(s string) error {
	if d.returned && strings.ContainsFunc(s, printableRune) {
		d.takeLine()
	}
	style := d.state.resolve(d.Base)
	n := len(d.line)
	merge := n > 0 && d.line[n-1].Style == style && d.line[n-1].Link == d.link
	available := math.MaxInt
	if d.maxLineBytes > 0 {
		available = d.maxLineBytes - d.lineBytes
		if !merge {
			available -= len(d.link)
		}
	}
	spanLimit := !merge && d.maxLineSpans > 0 && n == d.maxLineSpans
	if spanLimit {
		available = 0
	}
	accepted, refused := printablePrefix(s, max(0, available))
	if accepted != "" {
		if !merge {
			d.tail.Reset()
			d.line = append(d.line, Span{Style: style, Link: d.link})
			d.lineBytes += len(d.link)
		}
		d.tail.WriteString(accepted)
		d.line[len(d.line)-1].Text = d.tail.String()
		d.lineBytes += len(accepted)
	}
	if !refused {
		return nil
	}
	if spanLimit {
		return fmt.Errorf("%w: at most %d spans", ErrLineLimit, d.maxLineSpans)
	}
	return d.byteLimitError()
}

// Malformed UTF-8 grows. Count what it becomes before allocating it, or a piece that is too
// long would first become a large string.
func printablePrefix(s string, available int) (string, bool) {
	for at, r := range s {
		if droppedRune(r) {
			continue
		}
		size := utf8.RuneLen(r)
		if size > available {
			return Printable(s[:at]), true
		}
		available -= size
	}
	return Printable(s), false
}

func (d *Decoder) byteLimitError() error {
	return fmt.Errorf("%w: at most %d bytes", ErrLineLimit, d.maxLineBytes)
}

func (d *Decoder) takeLine() Line {
	line := d.line
	d.line = nil
	d.tail.Reset()
	d.lineBytes = 0
	d.returned = false
	return line
}

// An unsupported attribute must not hide the ones after it.
func (d *Decoder) sgr(ps ansi.Params) {
	if ps.Len() == 0 {
		// ESC [ m is a reset.
		d.state = rendition{}
		return
	}
	for i := 0; i < ps.Len(); i++ {
		group := ps.Group(i)
		if group.Len() == 0 {
			continue
		}
		switch code := group.At(0); code {
		case ansi.SGRUnderline:
			// 4:0 turns the underline off. Every other subparameter is a style of underline, which
			// a cell cannot tell apart.
			if group.Len() > 1 && group.At(1) == ansi.SGRNoUnderline {
				d.state.attributes.set(grid.Underline, false)
				continue
			}
			d.state.attributes.set(grid.Underline, true)
		case ansi.SGRForeground, ansi.SGRBackground, ansi.SGRUnderlineColor:
			colour, used, ok := colourAt(ps, i, group)
			i += used
			if !ok {
				continue
			}
			switch code {
			case ansi.SGRForeground:
				d.state.foreground = colour
			case ansi.SGRBackground:
				d.state.background = colour
			}
			// 58 sets the color of the underline, which a cell cannot keep. Its parameters still
			// have to be consumed.
		default:
			d.simple(code)
		}
	}
}

// maxColourArguments is the length of 2;r;g;b. What follows is another parameter.
const (
	rgbChannels        = 3
	maxColourArguments = 1 + rgbChannels
)

// colourAt reads both forms of an extended color, with semicolons and with colons.
func colourAt(ps ansi.Params, i int, group ansi.Parameter) (grid.Color, int, bool) {
	if group.Len() > 1 {
		args := make([]int, 0, group.Len()-1)
		for j := 1; j < group.Len(); j++ {
			args = append(args, group.At(j))
		}
		c, _, ok := colourOf(args)
		return c, 0, ok
	}
	args := make([]int, 0, maxColourArguments)
	for k := i + 1; k < ps.Len() && len(args) < cap(args); k++ {
		args = append(args, ps.At(k))
	}
	c, used, ok := colourOf(args)
	return c, used, ok
}

// A malformed color still consumes its parameters, or its channels would be read as
// attributes.
func colourOf(args []int) (grid.Color, int, bool) {
	if len(args) == 0 {
		return grid.Color{}, 0, false
	}
	switch args[0] {
	case ansi.SGRColorIndexed:
		if len(args) < 2 {
			return grid.Color{}, len(args), false
		}
		index, ok := byteParameter(args[1])
		return grid.PaletteColor(index), 2, ok
	case ansi.SGRColorRGB:
		channels, used := args[1:], 1
		if len(channels) == rgbChannels+1 {
			// The colon form has a color space before the channels.
			channels, used = channels[1:], 2
		}
		if len(channels) < rgbChannels {
			return grid.Color{}, len(args), false
		}
		used += rgbChannels
		r, okR := byteParameter(channels[0])
		g, okG := byteParameter(channels[1])
		b, okB := byteParameter(channels[2])
		if !okR || !okG || !okB {
			return grid.Color{}, used, false
		}
		return grid.RGBColor(r, g, b), used, true
	default:
		return grid.Color{}, 1, false
	}
}

func (d *Decoder) simple(code int) {
	switch {
	case code == ansi.SGRReset:
		d.state = rendition{}
	case code >= ansi.SGRForegroundFirst && code <= ansi.SGRForegroundLast:
		d.state.foreground = ansiColor(code - ansi.SGRForegroundFirst)
	case code == ansi.SGRForegroundDefault:
		d.state.foreground = grid.Color{}
	case code >= ansi.SGRBackgroundFirst && code <= ansi.SGRBackgroundLast:
		d.state.background = ansiColor(code - ansi.SGRBackgroundFirst)
	case code == ansi.SGRBackgroundDefault:
		d.state.background = grid.Color{}
	case code >= ansi.SGRBrightForegroundFirst && code <= ansi.SGRBrightForegroundLast:
		d.state.foreground = ansiColor(code - ansi.SGRBrightForegroundFirst + ansi.ColorsPerIntensity)
	case code >= ansi.SGRBrightBackgroundFirst && code <= ansi.SGRBrightBackgroundLast:
		d.state.background = ansiColor(code - ansi.SGRBrightBackgroundFirst + ansi.ColorsPerIntensity)
	default:
		if attr, on, ok := attribute(code); ok {
			d.state.attributes.set(attr, on)
		}
	}
}

// SGR 21 is a double underline. Reading it as "not bold" would turn off a style nobody
// ended.
func attribute(code int) (grid.Attr, bool, bool) {
	switch code {
	case ansi.SGRBold:
		return grid.Bold, true, true
	case ansi.SGRFaint:
		return grid.Dim, true, true
	case ansi.SGRItalic:
		return grid.Italic, true, true
	case ansi.SGRReverse:
		return grid.Reverse, true, true
	case ansi.SGRStrike:
		return grid.Strike, true, true
	case ansi.SGRDoubleUnderline:
		return grid.Underline, true, true
	case ansi.SGRNormalIntensity:
		return grid.Bold | grid.Dim, false, true
	case ansi.SGRNotItalic:
		return grid.Italic, false, true
	case ansi.SGRNotUnderlined:
		return grid.Underline, false, true
	case ansi.SGRNotReversed:
		return grid.Reverse, false, true
	case ansi.SGRNotStruckOut:
		return grid.Strike, false, true
	default:
		return 0, false, false
	}
}

// Converting a value above 255 would make another valid color of it.
func byteParameter(v int) (uint8, bool) {
	if v < 0 || v > math.MaxUint8 {
		return 0, false
	}
	return uint8(v), true
}

// ansiColor stays a palette entry, so it follows the user's theme.
func ansiColor(index int) grid.Color {
	if index < 0 || index >= 2*ansi.ColorsPerIntensity {
		return grid.Color{}
	}
	return grid.PaletteColor(uint8(index))
}
