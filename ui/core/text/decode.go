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

// DecoderConfig bounds each retained logical line independently of read chunks.
// Zero limits leave line admission unbounded. Bytes include printable UTF-8 text,
// each span's link target and an active target not represented by the last span.
// Escape framing has its own fixed scanner bound; discarded controls use no line budget.
type DecoderConfig struct {
	Base         grid.Style
	MaxLineBytes int
	MaxLineSpans int
}

var ErrLineLimit = errors.New("text: decoded line limit exceeded")

// Decoder retains lines, styles and incomplete escapes across output chunks.
// It belongs to one interface goroutine and must not be copied after first use;
// background producers post bytes rather than writing into it directly. Supported
// styles and links become [Span]s; other escapes are discarded so output cannot
// issue commands when repainted. Named and indexed colors stay palette entries
// ([grid.PaletteColor]), so they keep the colours of the user's theme.
//
// A carriage return starts the open line over: the text after it replaces the
// line, as output that redraws a progress line expects. Erasing escapes are
// discarded, so replacing the whole line is what keeps a shorter redraw from
// showing the tail of a longer one. The return waits for that text, so CRLF ends
// a line wherever a read splits it, and a final return leaves its line shown.
type Decoder struct {
	// Base supplies defaults for attributes and colors not explicitly overridden by
	// SGR. Changes affect subsequent text; existing spans keep their resolved style.
	Base grid.Style

	state rendition
	link  string
	scan  ansi.Scanner
	line  Line
	// Only the last span can grow. Builder strings keep earlier snapshots
	// immutable across appends, and Reset never reuses a finished span's bytes.
	tail strings.Builder

	maxLineBytes int
	maxLineSpans int
	lineBytes    int
	// returned holds a carriage return until text arrives to replace the line.
	returned bool
	failure  error
}

func NewDecoder(cfg DecoderConfig) (*Decoder, error) {
	if cfg.MaxLineBytes < 0 || cfg.MaxLineSpans < 0 {
		return nil, errors.New("text: decoder limits must not be negative")
	}
	return &Decoder{Base: cfg.Base, maxLineBytes: cfg.MaxLineBytes, maxLineSpans: cfg.MaxLineSpans}, nil
}

// Feed transfers completed lines even when later input exceeds a line limit.
// Refusal preserves the accepted open prefix, discards the remaining input and
// rejects further Feed calls until Reset. Read splits never change admission.
func (d *Decoder) Feed(chunk string) ([]Line, error) {
	if d.failure != nil || chunk == "" {
		return nil, d.failure
	}
	var lines []Line
	// Scanner consumes refused escape framing completely. Only output admission
	// failures stop this decoder; they are retained separately from framing errors.
	_ = d.scan.Feed(chunk, func(piece ansi.Piece) error {
		completed, err := d.piece(piece)
		lines = append(lines, completed...)
		d.failure = err
		return err
	})
	return lines, d.failure
}

// Open returns a detached snapshot of the unfinished line.
func (d *Decoder) Open() Line { return slices.Clone(d.line) }

// Flush ends the stream. An incomplete escape is discarded; a partial UTF-8
// character follows the malformed-byte policy and the same admission limits.
// Success transfers the final line once. Refusal leaves its accepted prefix in
// Open and remains observable until Reset; flushing cannot erase failed output.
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

// Reset starts a new stream with the configured limits and current Base.
func (d *Decoder) Reset() {
	d.state = rendition{}
	d.link = ""
	d.scan.Reset()
	d.takeLine()
	d.failure = nil
}

// Decode applies base only where SGR has not supplied an explicit override.
// An unfinished stream requires Decoder so partial sequences keep their state.
func Decode(s string, base grid.Style) []Line {
	d := Decoder{Base: base}
	// The zero decoder has no admission limits and cannot refuse retained text.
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
			// A private marker makes this somebody else's command that happens to end
			// in m — XTerm's modifyOtherKeys is CSI > Ps m — and reading its numbers as
			// select-graphic-rendition would style the text that follows by accident.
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

// Only the destination survives repainting. Link parameters belong to the source terminal.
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
		// The scanner may lend a much larger chunk; only an admitted target survives.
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

// writeLine writes text within one line, where each carriage return starts the
// line over.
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

// Chunk boundaries must not create additional style spans.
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

// Count normalized bytes before allocating them: malformed UTF-8 expands, and a
// large rejected piece must not first become a large temporary printable string.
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

// takeLine transfers the span slice and all its text to the caller.
func (d *Decoder) takeLine() Line {
	line := d.line
	d.line = nil
	d.tail.Reset()
	d.lineBytes = 0
	d.returned = false
	return line
}

// SGR parameters are independent; unsupported attributes must not discard supported ones.
func (d *Decoder) sgr(ps ansi.Params) {
	if ps.Len() == 0 {
		// A bare "ESC [ m" is a reset, which is what an empty parameter defaulting to
		// zero already means.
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
			// The one attribute with a shape of its own: "4:0" is off and every other
			// subparameter is a style of underline a cell cannot tell apart.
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
			// 58 is the colour of the underline, which a cell has nowhere to keep. It
			// is read this far so that its parameters cannot be mistaken for the next
			// request in the list.
		default:
			d.simple(code)
		}
	}
}

// maxColourArguments is the longest semicolon-form colour: 2;r;g;b. Reading
// further would consume the next independent SGR parameter.
const (
	rgbChannels        = 3
	maxColourArguments = 1 + rgbChannels
)

// Both extended-color parameter encodings share one reader; only their parameter locations differ.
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

// Consume every color parameter even when malformed, or channels can be misread as SGR attributes.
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
			// The colon form reserves a color-space field before RGB. Skip it so
			// it cannot be misread as the red channel.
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

// Use the specified underline meaning for SGR 21; treating it as not-bold would erase unrelated emphasis.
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

// Reject out-of-byte-range values before narrowing; conversion would turn
// a malformed value into a different, valid color.
func byteParameter(v int) (uint8, bool) {
	if v < 0 || v > math.MaxUint8 {
		return 0, false
	}
	return uint8(v), true
}

// ansiColor is a named colour: one of the terminal's sixteen palette entries, so
// output keeps the colours of the user's theme.
func ansiColor(index int) grid.Color {
	if index < 0 || index >= 2*ansi.ColorsPerIntensity {
		return grid.Color{}
	}
	return grid.PaletteColor(uint8(index))
}
