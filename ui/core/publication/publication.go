// Package publication admits permanent content and reports when it was written. A
// compositor writes it together with its live frame.
package publication

import (
	"cmp"
	"errors"
	"slices"
	"sync"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/enum"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

var (
	ErrLayoutNotReady = errors.New("publication: layout is not prepared at the viewport width")
	ErrCapacity       = errors.New("publication: no pending capacity")
	ErrClosed         = errors.New("publication: closed")
)

type Config struct {
	Limits
	Viewport Viewport
}

// Viewport is the size and the colors to capture content for. Its methods must be pure. One
// row at its width must satisfy [grid.ValidateTerminalSize].
type Viewport interface {
	Size() (width, height int)
	Ground() grid.Ground
}

// Limits bounds the content that waits to be written. Zero means the default.
type Limits struct {
	MaxItems        int
	MaxItemBytes    int64
	MaxPendingBytes int64
}

const (
	defaultMaxItems        = 128
	defaultMaxItemBytes    = 4 << 20
	defaultMaxPendingBytes = 8 << 20
)

// ID numbers accepted content. It is not a sequence of the writer.
type ID uint64

type State uint8

// Written means that the terminal has it, not that it was queued.
const (
	Accepted State = iota
	Written
	Failed
	UnknownPartial
)

// Status is a copy. Its Sequence is zero until the writer accepted the content.
type Status struct {
	ID       ID
	State    State
	Sequence uint64
	Err      error
}

// Receipt follows accepted content from any goroutine, without keeping the content or its
// publisher.
type Receipt struct{ record *record }

type record struct {
	mu     sync.RWMutex
	status Status
}

func (r Receipt) Snapshot() Status {
	r.record.mu.RLock()
	defer r.record.mu.RUnlock()
	return r.record.status
}

func (r *record) admit(sequence uint64) {
	r.mu.Lock()
	r.status.Sequence = sequence
	r.mu.Unlock()
}

func (r *record) settle(state State, err error) {
	r.mu.Lock()
	r.status.State, r.status.Err = state, err
	r.mu.Unlock()
}

type entry struct {
	content grid.Frozen
	receipt *record
}

type admitted struct {
	receipt *record
	bytes   int64
}

// Publisher belongs to the UI goroutine. Its capacity covers content until it is written,
// so a slow writer cannot grow a second queue. Capturing a drawable must not call back into
// the publisher. A Publisher must not be copied after first use.
type Publisher struct {
	_         identity.NoCopy
	cfg       Config
	next      ID
	bytes     int64
	pending   []*entry
	inflight  []admitted
	preparing bool
	phase     phase
	// refusal is why new content is refused, or nil while it is accepted.
	refusal      error
	lastSequence uint64
	written      uint64
	dirty        bool
	notifying    bool
	listeners    []*listener
	delivery     []*listener
}

type listener struct{ fn func() }

// A draining publisher refuses new content and still settles what it accepted. A closed
// one has settled everything.
type phase uint8

const (
	accepting phase = iota
	draining
	closed
)

func New(cfg Config) (*Publisher, error) {
	if identity.IsNil(cfg.Viewport) {
		return nil, errors.New("publication: capture requires a viewport")
	}
	limits, err := cfg.normalized()
	if err != nil {
		return nil, err
	}
	cfg.Limits = limits
	return &Publisher{cfg: cfg}, nil
}

func (l Limits) Validate() error { _, err := l.normalized(); return err }

func (l Limits) normalized() (Limits, error) {
	if l.MaxItems < 0 || l.MaxItemBytes < 0 || l.MaxPendingBytes < 0 {
		return Limits{}, errors.New("publication: invalid configuration")
	}
	l.MaxItems = cmp.Or(l.MaxItems, defaultMaxItems)
	l.MaxItemBytes = cmp.Or(l.MaxItemBytes, defaultMaxItemBytes)
	l.MaxPendingBytes = cmp.Or(l.MaxPendingBytes, defaultMaxPendingBytes)
	if l.MaxItemBytes > l.MaxPendingBytes {
		return Limits{}, errors.New("publication: item budget exceeds pending budget")
	}
	return l, nil
}

func (p *Publisher) assertIdle() {
	if p.preparing {
		panic("publication: mutation during content capture")
	}
}

// TryPublish captures body at the current width, for which a [grid.WidthPreparer] needs a
// layout. Retry after a bare [ErrCapacity] or [ErrLayoutNotReady]. A closed publisher may
// wrap one of them in its cause, and then there is nothing to wait for.
func (p *Publisher) TryPublish(body grid.Drawable) (Receipt, error) {
	p.assertIdle()
	if p.phase != accepting {
		return Receipt{}, p.refusal
	}
	p.preparing = true
	defer func() { p.preparing = false }()
	width, _ := p.cfg.Viewport.Size()
	if err := grid.ValidateTerminalSize(width, 1); err != nil {
		return Receipt{}, err
	}
	layout, ready := grid.PreparedLayout(body, width)
	if !ready {
		return Receipt{}, ErrLayoutNotReady
	}
	frozen, err := grid.Capture(grid.CaptureConfig{
		Content: layout, Width: width, Ground: p.cfg.Viewport.Ground(), MaxBytes: p.cfg.MaxItemBytes,
	})
	if err != nil {
		return Receipt{}, err
	}
	items, usedBytes := p.Pending()
	if frozen.RowCount() > 0 && items >= p.cfg.MaxItems || frozen.StoredBytes() > p.cfg.MaxPendingBytes-usedBytes {
		return Receipt{}, ErrCapacity
	}
	p.next++
	r := &record{status: Status{ID: p.next, State: Accepted}}
	if frozen.RowCount() == 0 {
		r.status.State = Written
		return Receipt{record: r}, nil
	}
	p.pending = append(p.pending, &entry{content: frozen, receipt: r})
	p.bytes += frozen.StoredBytes()
	p.dirty = true
	return Receipt{record: r}, nil
}

// The refusal is created once, because observers would take a new error for a change.
func closedRefusal(cause error) error {
	if cause == nil {
		return ErrClosed
	}
	if errors.Is(cause, ErrClosed) {
		return errors.Join(cause)
	}
	return errors.Join(ErrClosed, cause)
}

// CloseAdmission refuses new content. What was accepted can still be written, and Close
// settles the rest.
func (p *Publisher) CloseAdmission(err error) {
	p.assertIdle()
	if p.phase != accepting {
		return
	}
	p.phase, p.refusal = draining, closedRefusal(err)
	p.cfg.Viewport = nil
	p.dirty = true
}

// Batch is the content that waits for the next frame. Prepare and Commit belong to one turn
// with the write between them.
type Batch struct {
	entries []*entry
}

// Prepare does not change any receipt.
func (p *Publisher) Prepare() Batch {
	p.assertIdle()
	return Batch{entries: slices.Clone(p.pending)}
}

// Contents returns the captures in publication order.
func (b Batch) Contents() []grid.Frozen {
	out := make([]grid.Frozen, len(b.entries))
	for i, e := range b.entries {
		out[i] = e.content
	}
	return out
}

func (b Batch) Len() int { return len(b.entries) }

// Commit records the sequence at which the writer accepted b. It panics if b is stale or
// foreign, or if the sequence does not increase.
func (p *Publisher) Commit(b Batch, sequence uint64) {
	p.assertIdle()
	if len(b.entries) == 0 {
		return
	}
	if p.phase == closed || sequence == 0 || sequence <= p.lastSequence {
		panic("publication: invalid batch commit")
	}
	p.checkPrefix(b)
	p.inflight = slices.Grow(p.inflight, len(b.entries))
	for _, e := range b.entries {
		e.receipt.admit(sequence)
		p.inflight = append(p.inflight, admitted{receipt: e.receipt, bytes: e.content.StoredBytes()})
	}
	clear(p.pending[:len(b.entries)])
	p.pending = p.pending[len(b.entries):]
	if len(p.pending) == 0 {
		p.pending = nil
	}
	p.lastSequence = sequence
	p.Written(p.written)
	p.dirty = true
}

func (p *Publisher) checkPrefix(b Batch) {
	// Entries are only appended or removed from the front, so the first one identifies the
	// batch.
	if len(b.entries) > len(p.pending) || b.entries[0] != p.pending[0] {
		panic("publication: stale or foreign batch")
	}
}

// Written settles everything up to sequence. It may come before Commit, and an older
// sequence changes nothing.
func (p *Publisher) Written(sequence uint64) {
	p.assertIdle()
	p.written = max(p.written, sequence)
	n := 0
	for _, e := range p.inflight {
		if e.receipt.status.Sequence > p.written {
			break
		}
		e.receipt.settle(Written, nil)
		p.bytes -= e.bytes
		n++
	}
	clear(p.inflight[:n])
	p.inflight = p.inflight[n:]
	if len(p.inflight) == 0 {
		p.inflight = nil
	}
	if n > 0 {
		p.dirty = true
	}
}

// Close settles what is left. Content that still waits was not written and fails with err.
// Content the writer accepted may have been written in part, so its outcome is unknown.
func (p *Publisher) Close(err error) { p.fail(err, Batch{}) }

// FailAdmission settles b when nobody can tell whether the writer accepted it. Content
// outside of b fails with err. A zero b means that the frame carried none. It panics if b is
// stale or foreign.
func (p *Publisher) FailAdmission(b Batch, err error) { p.fail(err, b) }

func (p *Publisher) fail(err error, attempted Batch) {
	p.assertIdle()
	if p.phase == closed {
		return
	}
	if err == nil {
		err = ErrClosed
	}
	if len(attempted.entries) > 0 {
		p.checkPrefix(attempted)
	}
	p.phase, p.refusal = closed, closedRefusal(err)
	p.cfg.Viewport = nil
	for _, e := range attempted.entries {
		e.receipt.settle(UnknownPartial, err)
	}
	for _, e := range p.pending[len(attempted.entries):] {
		e.receipt.settle(Failed, err)
	}
	for _, e := range p.inflight {
		e.receipt.settle(UnknownPartial, err)
	}
	clear(p.pending)
	clear(p.inflight)
	p.pending, p.inflight = nil, nil
	p.bytes = 0
	p.dirty = true
}

// Pending returns what counts against the limits.
func (p *Publisher) Pending() (items int, bytes int64) {
	return len(p.pending) + len(p.inflight), p.bytes
}

// ViewportChanged tells subscribers that refused content may fit now. Accepted content does
// not change.
func (p *Publisher) ViewportChanged() {
	p.assertIdle()
	if p.phase == accepting {
		p.dirty = true
	}
}

// Subscribe calls fn after content was accepted, after progress and after a change of the
// viewport, until the returned function is called. fn runs in a later turn and never inside
// another method: a consumer can hold a read-only borrow across TryPublish. Any other
// implementation must do the same.
func (p *Publisher) Subscribe(fn func()) func() {
	p.assertIdle()
	if p.phase == closed || fn == nil {
		return func() {}
	}
	l := &listener{fn: fn}
	p.listeners = append(p.listeners, l)
	return func() {
		p.assertIdle()
		l.fn = nil
		if index := slices.Index(p.listeners, l); index >= 0 {
			p.listeners = slices.Delete(p.listeners, index, index+1)
		}
	}
}

// FlushNotifications calls the subscribers once the compositor has settled everything.
// Changes they cause wait for the next turn. After a panic the next flush goes on with the
// subscriber that follows.
func (p *Publisher) FlushNotifications() bool {
	p.assertIdle()
	if p.notifying {
		return false
	}
	if len(p.delivery) == 0 {
		if !p.dirty {
			return false
		}
		p.dirty = false
		if p.phase == closed {
			// This turn takes the subscribers with it. A Close during an earlier callback schedules
			// it for later.
			p.delivery, p.listeners = p.listeners, nil
		} else {
			p.delivery = slices.Clone(p.listeners)
		}
	}
	final := p.phase == closed && !p.dirty
	p.notifying = true
	defer func() { p.notifying = false }()
	for len(p.delivery) != 0 {
		l := p.delivery[0]
		p.delivery[0] = nil
		p.delivery = p.delivery[1:]
		if len(p.delivery) == 0 {
			p.delivery = nil
		}
		fn := l.fn
		if final {
			l.fn = nil
		}
		if fn != nil {
			fn()
		}
	}
	return true
}

var stateNames = [...]string{Accepted: "accepted", Written: "written", Failed: "failed", UnknownPartial: "unknown-partial"}

func (s State) String() string { return enum.Name(stateNames[:], s, "State") }
