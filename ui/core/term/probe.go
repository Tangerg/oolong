package term

import (
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/deadline"
	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/known"
)

const (
	// answerGrace bounds startup when the terminal answers nothing.
	answerGrace = 200 * time.Millisecond

	// probeInputBudget limits the input decoded before Open returns, because nobody takes
	// the events until then.
	probeInputBudget = 16 << 10
)

// queryWriter needs a deadline: a blocked write would hang Open while the terminal is
// in raw mode.
type queryWriter interface {
	io.StringWriter
	SetWriteDeadline(deadline time.Time) error
}

// probe reads the startup replies through the session's Stream, which the pump uses
// afterwards. Unfinished sequences, timing and the user's input survive the change.
type probe struct {
	raw    <-chan readResult
	out    queryWriter
	stream *input.Stream
	// deadline covers writing the queries as well as waiting for the replies.
	deadline  time.Time
	readBytes int

	graphicsQueryID uint32
	early           []input.Event
	end             *readResult
}

type graphicsProbeResult uint8

const (
	graphicsUnanswered graphicsProbeResult = iota
	graphicsAccepted
	graphicsRejected
)

type answers struct {
	kitty      graphicsProbeResult
	ground     grid.Ground
	attributes known.Value[input.DeviceAttributes]
	name       known.Value[string]
	version    known.Value[input.DeviceVersion]
	// keyboard is what is on, which can be less than was asked for.
	keyboard known.Value[input.KeyboardFeatures]
	cursor   known.Value[ansi.CursorStyle]
}

// answered reports whether DA1 has arrived, which is always asked last.
func (a answers) answered() bool {
	_, ok := a.attributes.Get()
	return ok
}

// run fails only on a transport error, after which part of a query could corrupt later
// output. A missing reply is not an error.
func (p *probe) run() (got answers, err error) {
	if deadlineErr := p.out.SetWriteDeadline(p.deadline); deadlineErr != nil {
		return got, deadlineErr
	}
	defer func() { err = errors.Join(err, p.out.SetWriteDeadline(time.Time{})) }()
	// A request number is never reused, so a late reply to another session cannot match.
	id, err := graphicsRequests.next()
	if err != nil {
		return got, err
	}
	p.graphicsQueryID = id
	var query strings.Builder
	if queryErr := graphics.QueryPNG(&query, p.graphicsQueryID); queryErr != nil {
		return got, queryErr
	}
	sequence := colorQuery(ansi.OSCBackground) + colorQuery(ansi.OSCForeground) + ansi.QueryTerminalVersion +
		ansi.QuerySecondaryAttributes + ansi.QueryCursorStyle + query.String() + ansi.QueryPrimaryAttributes
	written, err := p.out.WriteString(sequence)
	if err != nil {
		return got, err
	}
	if written != len(sequence) {
		return got, io.ErrShortWrite
	}

	timer := time.NewTimer(time.Until(p.deadline))
	defer timer.Stop()
	// An Escape key pressed during startup needs its own timeout.
	due := deadline.NewTimer()
	defer due.Stop()
	for !got.answered() {
		due.Schedule(p.stream.DueAt())
		select {
		case result := <-p.raw:
			if !p.read(result, &got) {
				return got, nil
			}
		case <-due.Channel():
			if !p.drainRaw(&got) {
				return got, nil
			}
			for _, ev := range p.stream.Expire(time.Now()) {
				p.take(ev, &got)
			}
		case <-timer.C:
			return got, nil
		}
	}
	return got, nil
}

func (p *probe) read(result readResult, got *answers) bool {
	p.readBytes += len(result.data)
	for _, ev := range result.decode(p.stream) {
		p.take(ev, got)
	}
	if result.err != nil {
		p.end = &readResult{at: result.at, err: result.err}
		return false
	}
	return p.readBytes < probeInputBudget
}

func (p *probe) drainRaw(got *answers) bool {
	for !got.answered() {
		select {
		case result := <-p.raw:
			if !p.read(result, got) {
				return false
			}
		default:
			return true
		}
	}
	return false
}

func (p *probe) take(ev input.Event, got *answers) {
	// Everything after DA1 is the user's input, even within one read.
	if got.answered() {
		p.early = append(p.early, ev)
		return
	}
	switch ev := ev.(type) {
	case input.OSC:
		switch ev.Command {
		case ansi.OSCForeground:
			got.ground.FG = reportedColor(ev.Params)
			return
		case ansi.OSCBackground:
			got.ground.BG = reportedColor(ev.Params)
			return
		}
		// A reply to a query of the program's own goes to the program.
		p.early = append(p.early, ev)
	case input.DCS:
		if style, ok := ansi.ParseCursorStyleReply(ev.Body); ok {
			if _, learned := got.cursor.Get(); !learned {
				got.cursor = known.Of(style)
			}
			return
		}
		if name, found := strings.CutPrefix(ev.Body, ">|"); found {
			got.name = known.Of(name)
			return
		}
		p.early = append(p.early, ev)
	case input.APC:
		result := p.graphicsResult(ev.Body)
		if result == graphicsUnanswered || got.kitty != graphicsUnanswered {
			p.early = append(p.early, ev)
			return
		}
		got.kitty = result
	case input.DeviceVersion:
		got.version = known.Of(ev)
	case input.KeyboardFlags:
		got.keyboard = known.Of(ev.Features)
	case input.DeviceAttributes:
		got.attributes = known.Of(ev)
	default:
		p.early = append(p.early, ev)
	}
}

func (p *probe) graphicsResult(body string) graphicsProbeResult {
	reply, err := graphics.ParseReply(body)
	if err != nil || p.graphicsQueryID == 0 || reply.ID != p.graphicsQueryID || reply.Number != 0 || reply.Placement != 0 {
		return graphicsUnanswered
	}
	if reply.Err() != nil {
		return graphicsRejected
	}
	return graphicsAccepted
}

func colorQuery(command int) string {
	return ansi.OSCPrefix(command) + "?" + commandEnd
}

// sixelAttribute is the DA1 attribute for Sixel graphics.
const sixelAttribute = 4

// graphics rules Kitty out once DA1 has arrived without a Kitty reply. TERM may still
// name a terminal that supports it, but that can be the one outside a multiplexer.
func (a answers) graphics(hint graphics.Protocol) graphics.Protocol {
	if a.kitty == graphicsAccepted {
		return graphics.Kitty
	}
	attributes, answered := a.attributes.Get()
	sixel := answered && attributes.Has(sixelAttribute)
	name, _ := a.name.Get()
	protocol := hint.Negotiated(name, sixel)
	if protocol == graphics.Kitty && (answered || a.kitty == graphicsRejected) {
		if sixel {
			return graphics.Sixel
		}
		return graphics.None
	}
	return protocol
}

func reportedColor(spec string) grid.Color {
	rgb, ok := parseXParseColor(spec)
	if !ok {
		return grid.Color{}
	}
	return grid.RGBColor(rgb.R, rgb.G, rgb.B)
}

// parseXParseColor scales each channel by its number of digits: f and ffff are both
// full brightness. rxvt-unicode answers with rgba for a translucent window; the alpha
// is checked and ignored.
func parseXParseColor(spec string) (grid.RGB, bool) {
	var channels [4]uint8
	count := len(channels) - 1
	body, ok := strings.CutPrefix(spec, "rgb:")
	if !ok {
		body, ok = strings.CutPrefix(spec, "rgba:")
		count = len(channels)
	}
	parts := strings.Split(body, "/")
	if !ok || len(parts) != count {
		return grid.RGB{}, false
	}
	for i, part := range parts {
		if channels[i], ok = parseChannel(part); !ok {
			return grid.RGB{}, false
		}
	}
	return grid.RGB{R: channels[0], G: channels[1], B: channels[2]}, true
}

// maxChannelDigits is the widest channel that XParseColor allows.
const (
	maxChannelDigits = 4
	hexDigitBits     = 4
)

func parseChannel(s string) (uint8, bool) {
	if len(s) == 0 || len(s) > maxChannelDigits {
		return 0, false
	}
	value, err := strconv.ParseUint(s, 16, hexDigitBits*maxChannelDigits)
	if err != nil {
		return 0, false
	}
	full := uint64(1)<<(hexDigitBits*len(s)) - 1
	return scaleChannel(value, full), true
}

func scaleChannel(value, full uint64) uint8 {
	scaled := (value*math.MaxUint8 + full/2) / full
	if scaled >= math.MaxUint8 {
		return math.MaxUint8
	}
	return uint8(scaled)
}
