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

// Stream decodes a transport's bytes with their arrival times and settles clipboard
// reads. It has no goroutine: its driver calls Feed for every read and Expire at DueAt.
// The zero value has a fresh parser, [DefaultEscapeTimeout] and no clipboard. A Stream
// belongs to one goroutine and must not be copied after first use.
type Stream struct {
	_ identity.NoCopy

	parser    *Parser
	grace     time.Duration
	clipboard *clipboard.Channel

	deadline time.Time
}

type StreamConfig struct {
	Keyboard KeyboardDialect
	// Grace is how long an ambiguous sequence waits for more bytes. Zero means
	// [DefaultEscapeTimeout].
	Grace time.Duration
	// Clipboard takes the replies to its own reads, which then do not arrive as events.
	// Without it every OSC does.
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

// NewStream panics for an invalid configuration, which [StreamConfig.Validate] can
// check first.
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

// Reset drops an incomplete sequence and its deadline, for a break in which bytes may
// have been lost.
func (s *Stream) Reset() {
	if s.parser != nil {
		*s.parser = Parser{keyboard: s.parser.keyboard}
	}
	s.deadline = time.Time{}
}

// Feed decodes the bytes of one read, which ended at at. An ambiguity that was due by
// then is settled first. Each event carries the arrival of its first byte. The returned
// slice belongs to the caller.
func (s *Stream) Feed(chunk []byte, at time.Time) []Event {
	events := s.Expire(at)
	if len(chunk) == 0 {
		return events
	}
	events = append(events, s.settle(s.decoder().feed(chunk, at))...)
	s.arm(at)
	return events
}

// Expire settles an ambiguous sequence. Call it at the time [Stream.DueAt] reports.
func (s *Stream) Expire(at time.Time) []Event {
	if due, waiting := s.DueAt(); !waiting || at.Before(due) {
		return nil
	}
	events := s.settle(s.parser.expire())
	s.arm(at)
	return events
}

// Flush ends the stream as [Parser.Flush] does.
func (s *Stream) Flush(at time.Time) []Event {
	events := s.Expire(at)
	s.deadline = time.Time{}
	return append(events, s.settle(s.decoder().drain(inputEnded))...)
}

// DueAt is when an ambiguous sequence must be settled, if one is waiting.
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

// A clipboard reply goes to the read that asked for it, never to the focused view.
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
