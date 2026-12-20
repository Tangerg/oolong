// Package publication owns admission and settlement of permanent content.
// It has no terminal writer: the session compositor commits accepted candidates
// together with its live frame and projects writer progress back into receipts.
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

// Admission errors transfer no responsibility and leave the producer-owned content intact.
var (
	ErrLayoutNotReady = errors.New("publication: layout is not prepared at the viewport width")
	ErrCapacity       = errors.New("publication: no pending capacity")
	ErrClosed         = errors.New("publication: closed")
)

type Config struct {
	Limits
	Viewport Viewport
}

// Viewport supplies the current cell dimensions and terminal colours for each
// capture on the UI owner. Both queries must be pure. An inline canvas or an
// independent grid surface can supply it. One row at the capture width must
// satisfy [grid.ValidateTerminalSize] before layout is requested.
type Viewport interface {
	Size() (width, height int)
	Ground() grid.Ground
}

// Limits bounds retained captures independently of host geometry. Zero fields
// use conservative defaults for one item and for the session as a whole.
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

// ID identifies an accepted publication independently of its eventual writer sequence.
type ID uint64

type State uint8

// Publication states never infer a physical write from queue admission.
const (
	Accepted State = iota
	Written
	Failed
	UnknownPartial
)

// Status is a detached receipt value; Sequence is zero until writer admission.
type Status struct {
	ID       ID
	State    State
	Sequence uint64
	Err      error
}

// Receipt is a concurrency-safe projection of one accepted responsibility.
// Retaining it does not retain content or the publisher. ID is not a wire sequence.
type Receipt struct{ record *record }

type record struct {
	mu     sync.RWMutex
	status Status
}

// Snapshot may be read concurrently with owner-side settlement and retains no content.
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

// Publisher belongs to the UI owner. Capacity covers both not-yet-composed and
// accepted-by-writer items; a slow writer cannot move growth into an unbounded
// second queue. Drawable callbacks run during Capture, before admission, and
// cannot reenter publisher mutation. Deferred progress subscribers run only in
// FlushNotifications after the compositor has settled all owners.
// A Publisher must not be copied after first use.
type Publisher struct {
	_         identity.NoCopy
	cfg       Config
	next      ID
	bytes     int64
	pending   []*entry
	inflight  []admitted
	preparing bool
	phase     phase
	// refusal is why new content is refused. It is nil exactly while the phase
	// is accepting; closing replaces a draining cause because settlement, not
	// the earlier admission stop, then explains every refusal.
	refusal      error
	lastSequence uint64
	written      uint64
	dirty        bool
	notifying    bool
	listeners    []*listener
	delivery     []*listener
}

type listener struct{ fn func() }

// phase orders a publisher's lifetime. Draining refuses new content while the
// compositor still writes and settles what was accepted; closed has settled
// every accepted responsibility.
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

// TryPublish freezes a complete drawable at the current viewport width. A
// [grid.WidthPreparer] must have a prepared projection there. ErrLayoutNotReady
// leaves the body with its caller to prepare and retry.
// Only a direct [ErrCapacity] or [ErrLayoutNotReady] indicates a wait.
// A closed publisher can preserve either one as part of its terminal cause.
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

// A refusal belongs to its closing transition; reading it must not manufacture a
// new error identity that observers would publish as another state change.
func closedRefusal(cause error) error {
	if cause == nil {
		return ErrClosed
	}
	if errors.Is(cause, ErrClosed) {
		return errors.Join(cause)
	}
	return errors.Join(ErrClosed, cause)
}

// CloseAdmission ends new requests while preserving every accepted contribution
// for the compositor's final frame and writer drain. Close settles any
// responsibilities still outstanding.
func (p *Publisher) CloseAdmission(err error) {
	p.assertIdle()
	if p.phase != accepting {
		return
	}
	p.phase, p.refusal = draining, closedRefusal(err)
	p.cfg.Viewport = nil
	p.dirty = true
}

// Batch names a pending prefix. Reading it cannot advance any receipt. Prepare
// and Commit belong to one owner turn with writer admission between them.
type Batch struct {
	entries []*entry
}

// Prepare snapshots the pending prefix without removing it or advancing any receipt.
func (p *Publisher) Prepare() Batch {
	p.assertIdle()
	return Batch{entries: slices.Clone(p.pending)}
}

// Contents returns the frozen captures in publication order, in a caller-owned slice.
func (b Batch) Contents() []grid.Frozen {
	out := make([]grid.Frozen, len(b.entries))
	for i, e := range b.entries {
		out[i] = e.content
	}
	return out
}

func (b Batch) Len() int { return len(b.entries) }

// Commit cannot fail after writer admission. A stale batch, wrong owner or
// non-monotonic sequence is a compositor programming error and panics.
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
	// Entries are unique to this queue. Only appends and prefix removal can
	// intervene, so the first entry identifies the entire nonempty prefix.
	if len(b.entries) > len(p.pending) || b.entries[0] != p.pending[0] {
		panic("publication: stale or foreign batch")
	}
}

// Written projects the physical writer watermark, including completion reported
// between writer admission and Commit. Earlier observations cannot undo it.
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

// Close terminates every accepted responsibility with err. Still-pending items
// are definitely unwritten and fail; an item a writer accepted may have reached
// the terminal in part, so it settles as unknown partial.
func (p *Publisher) Close(err error) { p.fail(err, Batch{}) }

// FailAdmission settles an attempted batch when the transport returned no reliable
// admission decision. A zero batch means that frame carried no publications.
// A later contribution outside the attempted prefix is definitely unwritten.
// It panics for a nonempty stale or foreign batch.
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

// Pending reports the items and bytes charged to capacity until writer settlement.
func (p *Publisher) Pending() (items int, bytes int64) {
	return len(p.pending) + len(p.inflight), p.bytes
}

// ViewportChanged schedules a retry after the capture width or ground changes.
// Previously refused bodies may now fit. Accepted captures remain immutable.
func (p *Publisher) ViewportChanged() {
	p.assertIdle()
	if p.phase == accepting {
		p.dirty = true
	}
}

// Subscribe observes admission, progress and changes to the capture viewport on a later UI-owner turn,
// after both producer and consumer finish the current responsibility transfer.
// Consumers can hold read-only borrows across TryPublish, so fn must not run from
// Subscribe, TryPublish, capture, candidate commit or transport settlement. The
// returned cancellation is idempotent. Alternate implementations of a consumer's
// publication subscription follow this same contract; Publisher dispatches through
// FlushNotifications after all owners have settled.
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

// FlushNotifications is called after the compositor has settled all owners.
// Transitions requested by callbacks remain dirty for the next turn, so they
// cannot recursively observe a half-committed frame or starve terminal input.
// If a callback exits abnormally, the next flush resumes with its successor.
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
			// The terminal turn takes the registry itself. A Close during an
			// earlier callback instead schedules this turn after its delivery.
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
