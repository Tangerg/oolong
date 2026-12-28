// Package clipboard copies and reads text with OSC 52. The caller owns the transport.
package clipboard

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/ansi"
)

const (
	queryPayload = "?"
	escape       = string(rune(ansi.Escape))
)

// Selection names a clipboard. Zero means [System].
type Selection byte

const (
	System  Selection = 'c'
	Primary Selection = 'p'
)

type Config struct {
	// TmuxPassthrough wraps requests for a tmux that allows passthrough. The OSC 52
	// support of tmux itself needs no wrapping.
	TmuxPassthrough bool
}

// MaxPayload is the largest text [Channel.Copy] carries, in bytes. A terminal or
// multiplexer that is sent more than it accepts silently drops all of it.
const MaxPayload = 100_000

// A terminal may refuse a query without answering it.
const responseTimeout = 10 * time.Second

var (
	ErrTooLarge    = errors.New("clipboard: text exceeds MaxPayload")
	ErrPending     = errors.New("clipboard: an earlier query remains unanswered")
	ErrSelection   = errors.New("clipboard: unsupported selection")
	ErrResponse    = errors.New("clipboard: invalid response")
	ErrInterrupted = errors.New("clipboard: terminal ownership interrupted")
)

// Channel is the one OSC 52 path of a transport. The zero value is ready, and a nil
// Channel refuses every operation. Methods are safe for concurrent use. A Channel
// must not be copied after first use.
//
// A reply does not say which query it answers. A query therefore keeps the path until
// its reply arrives, even after its caller stopped waiting, and a transport needs the
// same Channel for as long as it reads replies.
type Channel struct {
	passthrough bool
	mu          sync.Mutex
	pending     *query
}

type query struct {
	selection      Selection
	started, until time.Time
	// delivery is nil once the caller has its result.
	delivery chan readResult
}

type readResult struct {
	text string
	err  error
}

func New(cfg Config) *Channel { return &Channel{passthrough: cfg.TmuxPassthrough} }

// Copy returns the sequence that puts text on a clipboard. Text over [MaxPayload] is
// refused with [ErrTooLarge]. The sequence carries it as base64, so no text can end
// the sequence early.
func (c *Channel) Copy(sel Selection, text string) (string, error) {
	selection, valid := normalized(sel)
	switch {
	case c == nil:
		return "", errors.ErrUnsupported
	case !valid:
		return "", ErrSelection
	case len(text) > MaxPayload:
		return "", ErrTooLarge
	}
	return c.wrap(encode(selection, base64.StdEncoding.EncodeToString([]byte(text)))), nil
}

// Read sends a query and waits for its reply, for ctx or for the response deadline,
// whichever settles first. An empty clipboard is a successful result.
//
// send hands the query over. It must not wait for delivery or call the Channel. If it
// fails it must not have sent anything, and Read returns its error unchanged.
// [ErrPending] means an earlier query still has the path.
//
// Only a reply that began after the query was sent counts.
func (c *Channel) Read(ctx context.Context, sel Selection, send func(string) error) (string, error) {
	selection, valid := normalized(sel)
	if c == nil || send == nil {
		return "", errors.ErrUnsupported
	}
	if !valid {
		return "", ErrSelection
	}
	if err := ctx.Err(); err != nil {
		return "", context.Cause(ctx)
	}
	delivery := make(chan readResult, 1)
	q := &query{selection: selection, delivery: delivery}
	if err := c.admit(ctx, q, send); err != nil {
		return "", err
	}
	timer := time.NewTimer(time.Until(q.until))
	defer timer.Stop()
	select {
	case result := <-delivery:
		return result.text, result.err
	case <-ctx.Done():
		c.settle(q, readResult{err: context.Cause(ctx)})
	case <-timer.C:
		c.settle(q, readResult{err: context.DeadlineExceeded})
	}
	result := <-delivery
	return result.text, result.err
}

// Answer takes a decoded reply and reports whether it answers the pending query. If so
// the path is free again, even when the payload is invalid or nobody waits for it.
// started and completed are when its first and last byte were received.
//
// A reply matches when it names the queried selection or none: tmux leaves the field
// empty when the terminal it asked named several, as xterm names "s0" for an unnamed
// query.
func (c *Channel) Answer(params string, started, completed time.Time) bool {
	return c.answer(params, started, completed, false)
}

// Reject is Answer for a complete reply whose payload was too long to keep. prefix
// holds its selection and semicolon. The waiting read fails with [ErrResponse].
func (c *Channel) Reject(prefix string, started, completed time.Time) bool {
	return c.answer(prefix, started, completed, true)
}

func (c *Channel) answer(params string, started, completed time.Time, rejected bool) bool {
	if c == nil || completed.Before(started) {
		return false
	}
	selection, payload, found := strings.Cut(params, ";")
	if !found {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	q := c.pending
	if q == nil || selection != "" && selection != string(q.selection) || !started.After(q.started) {
		return false
	}
	c.pending = nil
	if q.delivery == nil {
		return true
	}
	result := readResult{err: ErrResponse}
	if !completed.Before(q.until) {
		result.err = context.DeadlineExceeded
	} else if !rejected {
		result.text, result.err = decodePayload(payload)
	}
	q.settleLocked(result)
	return true
}

// Interrupt fails the waiting read because the foreground changed hands. The terminal
// can still answer, so the query keeps the path.
func (c *Channel) Interrupt() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending != nil {
		c.pending.settleLocked(readResult{err: ErrInterrupted})
	}
}

func (c *Channel) settle(q *query, result readResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	q.settleLocked(result)
}

func (q *query) settleLocked(result readResult) {
	if q.delivery != nil {
		q.delivery <- result
		q.delivery = nil
	}
}

func (c *Channel) admit(ctx context.Context, q *query, send func(string) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending != nil {
		return ErrPending
	}
	if err := ctx.Err(); err != nil {
		return context.Cause(ctx)
	}
	q.started = time.Now()
	q.until = q.started.Add(responseTimeout)
	c.pending = q
	if err := send(c.wrap(encode(q.selection, queryPayload))); err != nil {
		c.pending = nil
		return err
	}
	return nil
}

func (c *Channel) wrap(sequence string) string {
	if !c.passthrough {
		return sequence
	}
	// tmux passthrough doubles every escape of the inner sequence.
	inner := strings.ReplaceAll(sequence, escape, escape+escape)
	return ansi.DCSIntroducer + "tmux;" + inner + ansi.ST
}

func normalized(sel Selection) (Selection, bool) {
	switch sel {
	case 0:
		return System, true
	case System, Primary:
		return sel, true
	default:
		return 0, false
	}
}

func decodePayload(payload string) (string, error) {
	if len(payload) > base64.StdEncoding.EncodedLen(MaxPayload) {
		return "", ErrResponse
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(raw) > MaxPayload {
		return "", ErrResponse
	}
	value := strings.ToValidUTF8(string(raw), string(utf8.RuneError))
	if len(value) > MaxPayload {
		return "", ErrResponse
	}
	return value, nil
}

// Multiplexers recognize ST more reliably than BEL.
func encode(sel Selection, payload string) string {
	var b strings.Builder
	b.WriteString(ansi.OSCPrefix(ansi.OSCClipboard))
	b.WriteByte(byte(sel))
	b.WriteByte(';')
	b.WriteString(payload)
	b.WriteString(ansi.ST)
	return b.String()
}
