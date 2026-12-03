package input

import (
	"cmp"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Stream owns parser ambiguity, event timing and clipboard reply settlement together
// so transports cannot decode bytes independently of their deadlines. Drivers supply
// bytes, wait until DueAt and call Expire; Stream owns no goroutine or I/O. The zero
// value uses a fresh parser, [DefaultEscapeTimeout] and no clipboard. A Stream belongs
// to one decoder goroutine and must not be copied after first use.
type Stream struct {
	_ identity.NoCopy

	parser    *Parser
	grace     time.Duration
	clipboard *clipboard.Channel

	// The parser owns whether pending bytes are ambiguous. The stream adds their deadline.
	deadline time.Time
}

type StreamConfig struct {
	Keyboard KeyboardDialect
	// Grace is how long an ambiguous sequence waits for the bytes that would settle
	// it. Zero uses [DefaultEscapeTimeout]; negative values are invalid.
	Grace time.Duration
	// Clipboard consumes replies for this session's reads. Solicited results travel
	// to their requesting caller, never through focus-based input routing. Nil
	// leaves all OSC commands uninterpreted.
	Clipboard *clipboard.Channel
}

var ErrInvalidEscapeGrace = errors.New("input: invalid escape grace")

func (c StreamConfig) Validate() error {
	if err := c.Keyboard.Validate(); err != nil {
		return err
	}
	if c.Grace < 0 {
		return fmt.Errorf("%w: %s", ErrInvalidEscapeGrace, c.Grace)
	}
	return nil
}

// NewStream panics for invalid configuration. External settings can be checked with [StreamConfig.Validate].
func NewStream(cfg StreamConfig) *Stream {
	if err := cfg.Validate(); err != nil {
		panic(err)
	}
	return &Stream{grace: cfg.Grace, clipboard: cfg.Clipboard, parser: &Parser{keyboard: cfg.Keyboard}}
}

func (s *Stream) decoder() *Parser {
	if s.parser == nil {
		s.parser = &Parser{}
	}
	return s.parser
}

// Reset discards incomplete framing and its deadline at a break in transport
// ownership. No key or paste can be inferred from bytes the next reader missed.
func (s *Stream) Reset() {
	if s.parser != nil {
		*s.parser = Parser{keyboard: s.parser.keyboard}
	}
	s.deadline = time.Time{}
}

// Feed decodes the next bytes, stamped with when they arrived.
//
// Drivers record at when the transport read completes, before queueing the bytes.
// An arrival at or after a pending deadline first settles that ambiguity.
// Each decoded unit keeps its first byte's observation across read boundaries;
// deciding an Escape later does not change when its bytes actually arrived.
//
// The returned slice is the caller's. Whether the parse is now waiting on time is
// answered by [Stream.DueAt], which every feed brings up to date.
func (s *Stream) Feed(chunk []byte, at time.Time) []Event {
	events := s.Expire(at)
	if len(chunk) == 0 {
		return events
	}
	events = append(events, s.settle(s.decoder().feed(chunk, at))...)
	s.arm(at)
	return events
}

// Expire settles what only time could settle: a lone escape becomes the Escape key.
// A driver calls it when the moment [Stream.DueAt] reported has arrived.
func (s *Stream) Expire(at time.Time) []Event {
	if due, waiting := s.DueAt(); !waiting || at.Before(due) {
		return nil
	}
	events := s.settle(s.parser.expire())
	s.arm(at)
	return events
}

// Flush ends the stream. A buffered escape becomes the Escape key. Incomplete
// characters and control strings are dropped because the rest is never coming.
// An open bracketed paste remains incomplete as described by [Parser.Flush].
func (s *Stream) Flush(at time.Time) []Event {
	events := s.Expire(at)
	s.deadline = time.Time{}
	return append(events, s.settle(s.decoder().drain(inputEnded))...)
}

// DueAt is when a waiting ambiguous sequence must be settled, if one is waiting.
//
// A driver that parks until something happens has to know to wake then, or a lone
// escape is never delivered at all.
func (s *Stream) DueAt() (time.Time, bool) {
	return s.deadline, s.parser != nil && s.parser.Ambiguous()
}

func (s *Stream) arm(at time.Time) {
	if s.parser.Ambiguous() {
		s.deadline = at.Add(cmp.Or(s.grace, DefaultEscapeTimeout))
		return
	}
	s.deadline = time.Time{}
}

// Reply settlement happens before input delivery so a later focus change cannot
// turn a solicited result into a new user paste.
func (s *Stream) settle(received []receivedEvent) []Event {
	var events []Event
	for _, item := range received {
		switch event := item.event.(type) {
		case OSC:
			if event.Command == ansi.OSCClipboard && s.clipboard.Answer(event.Params, item.started, item.completed) {
				continue
			}
		case OSCRejection:
			if event.Command == ansi.OSCClipboard && s.clipboard.Reject(event.Prefix, item.started, item.completed) {
				continue
			}
		}
		events = append(events, Stamp(item.event, item.started))
	}
	return events
}
