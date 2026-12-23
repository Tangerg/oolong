package input

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// DefaultEscapeTimeout is how long a lone Escape waits for the rest of a sequence.
const DefaultEscapeTimeout = 30 * time.Millisecond

const esc = ansi.Escape

// introducerLen covers Escape and the byte that selects the family.
const introducerLen = 2

const (
	// An OSC too long to keep still reports its first parameter within this limit.
	maxParameterBytes = 64 << 10

	// A terminal may open a paste and never close it. At this limit the text so far is
	// delivered and a new paste begins. Every malformed byte can grow to a replacement.
	maxPaste = (MaxDecodedEventBytes - eventOverhead) / len(replacement)
)

const replacement = string(utf8.RuneError)

// KeyboardDialect decides how a sequence is read that xterm and Kitty use differently.
type KeyboardDialect uint8

const (
	XTermKeyboard KeyboardDialect = iota
	KittyKeyboard
)

var ErrInvalidKeyboardDialect = errors.New("input: invalid keyboard dialect")

func (d KeyboardDialect) Validate() error {
	if d > KittyKeyboard {
		return fmt.Errorf("%w: %d", ErrInvalidKeyboardDialect, d)
	}
	return nil
}

type ParserConfig struct {
	// Keyboard is the dialect to read. In xterm's a modified F3 looks like a cursor
	// position reply, so ask for the position with CSI ?6n.
	Keyboard KeyboardDialect
}

// NewParser panics for an invalid dialect.
func NewParser(cfg ParserConfig) *Parser {
	if err := cfg.Keyboard.Validate(); err != nil {
		panic(err)
	}
	return &Parser{keyboard: cfg.Keyboard}
}

// frameKind is the payload being read. Its bytes never become keys, however long they
// take to arrive.
type frameKind uint8

const (
	noFrame frameKind = iota
	pasteFrame
	x10MouseFrame
	// overrunFrame skips a control sequence whose parameters were too long.
	overrunFrame
	stringFrame
)

// Parser decodes bytes that arrive in arbitrary chunks. It has no clock: while
// Ambiguous reports true, call Expire once the Escape timeout has passed. A Parser
// belongs to one goroutine and must not be copied after first use.
type Parser struct {
	_        identity.NoCopy
	keyboard KeyboardDialect

	buf       []byte
	controlAt int
	frame     frameKind
	paste     []byte
	str       controlString
	arrivals  []arrivedBytes
	origin    arrival
	hasOrigin bool
}

func (p *Parser) Feed(b []byte) []Event {
	return eventsOnly(p.feed(b, time.Time{}))
}

func (p *Parser) feed(b []byte, at time.Time) []receivedEvent {
	p.buffer(b, at)
	return p.drain(inputAvailable)
}

// Flush ends the byte stream. A buffered Escape becomes a key and what follows it
// ordinary input. An incomplete character, control string or mouse report is dropped. An
// open paste stays incomplete, because cutting it short would corrupt the text. Use
// Expire while input can still arrive.
func (p *Parser) Flush() []Event { return eventsOnly(p.drain(inputEnded)) }

// Pending reports whether the parser waits for more bytes, including the rest of a
// paste or a string. Only Ambiguous calls for a timeout.
func (p *Parser) Pending() bool {
	return len(p.buf) > 0 || p.frame != noFrame
}

// Ambiguous reports whether a timeout can settle the pending bytes. A partial character,
// paste, mouse report or string must wait for more.
func (p *Parser) Ambiguous() bool {
	return p.frame == noFrame && len(p.buf) > 0 && p.buf[0] == esc
}

// Expire settles an ambiguous Escape. Input may continue.
func (p *Parser) Expire() []Event {
	return eventsOnly(p.expire())
}

func (p *Parser) expire() []receivedEvent {
	if !p.Ambiguous() {
		return nil
	}
	return p.drain(escapeExpired)
}

type parseTrigger uint8

const (
	inputAvailable parseTrigger = iota
	escapeExpired
	inputEnded
)

func (p *Parser) drain(trigger parseTrigger) (events []receivedEvent) {
	initial := len(p.buf)
	observations := len(p.arrivals)
	defer func() {
		if len(p.buf) > 0 && len(p.buf) < initial/2 {
			// The undecided tail is short. Cloning it releases the read buffer while input is
			// idle.
			p.buf = bytes.Clone(p.buf)
		}
		if len(p.arrivals) > 0 && len(p.arrivals) < observations/2 {
			p.arrivals = slices.Clone(p.arrivals)
		}
	}()
	for {
		event, advanced := p.advance(trigger)
		if !advanced {
			return events
		}
		if event != nil {
			events = append(events, receivedEvent{event: event, arrival: p.origin})
		}
		if p.frame == noFrame {
			p.origin, p.hasOrigin = arrival{}, false
		}
	}
}

// advance reports false while it waits for bytes. True with a nil event means input
// that produces none.
func (p *Parser) advance(trigger parseTrigger) (Event, bool) {
	switch p.frame {
	case pasteFrame:
		return p.advancePaste()
	case x10MouseFrame:
		return p.advanceX10Mouse(trigger)
	case overrunFrame:
		return p.advanceOverrun(trigger)
	case stringFrame:
		return p.advanceString(trigger)
	default:
		return p.advanceInput(trigger)
	}
}

func (p *Parser) advanceOverrun(trigger parseTrigger) (Event, bool) {
	if p.skipParams() {
		return nil, true
	}
	if trigger == inputEnded {
		p.frame = noFrame
		return nil, true
	}
	return nil, false
}

func (p *Parser) advanceString(trigger parseTrigger) (Event, bool) {
	if event, advanced := p.readString(); advanced {
		return event, true
	}
	if trigger != inputEnded {
		return nil, false
	}
	p.take(len(p.buf))
	p.abandonString()
	return nil, true
}

func (p *Parser) advancePaste() (Event, bool) {
	text, done := p.readPaste()
	if !done || text == "" {
		return nil, done
	}
	return Paste{Text: strings.ToValidUTF8(text, replacement)}, true
}

func (p *Parser) advanceInput(trigger parseTrigger) (Event, bool) {
	if len(p.buf) == 0 {
		return nil, false
	}
	n, event, done := p.decode(p.buf, trigger)
	if done {
		p.take(n)
		return event, true
	}
	if trigger == inputAvailable || trigger == escapeExpired && p.buf[0] != esc {
		return nil, false
	}
	if p.buf[0] == esc {
		p.take(1)
		return Key{Code: Esc}, true
	}
	// The rest of this character will never arrive, but what follows may be readable.
	p.take(1)
	return nil, true
}

// skipParams drops the rest of an overlong control sequence and reports whether it
// found the end. Read as text the bytes would be a flood of keystrokes.
func (p *Parser) skipParams() bool {
	i := 0
	for i < len(p.buf) && ansi.Body(p.buf[i]) {
		i++
	}
	if i >= len(p.buf) {
		p.take(i)
		return false
	}
	// Any other byte starts something new.
	if ansi.Final(p.buf[i]) {
		i++
	}
	p.take(i)
	p.frame = noFrame
	return true
}

// take releases an empty buffer, so an idle parser holds nothing.
func (p *Parser) take(n int) {
	p.consumeArrival(n)
	p.controlAt = 0
	p.buf = p.buf[n:]
	if len(p.buf) == 0 {
		p.buf = nil
	}
}
