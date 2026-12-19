package content

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/enum"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Source and preparation errors preserve the failed stage without advancing it.
var (
	ErrSourceClosed       = errors.New("content: source already ended")
	ErrSourceLimit        = errors.New("content: source exceeds its byte budget")
	ErrStalePreparation   = errors.New("content: preparation was superseded or already accepted")
	ErrForeignPreparation = errors.New("content: preparation belongs to another document")
)

// Revision identifies one immutable source version within its document.
// The initial empty source is revision 1. Zero means no accepted preparation.
type Revision uint64

type DocumentState uint8

const (
	Receiving DocumentState = iota
	Preparing
	Finalizing
	Final
	Partial
	Failed
)

const defaultMaxSourceBytes = 4 << 20

// StreamConfig bounds source retention independently of renderer preparation.
// A zero MaxSourceBytes selects the package default.
type StreamConfig struct {
	MaxSourceBytes int
}

type sourceVersion struct {
	owner      *byte
	revision   Revision
	projection *byte
}

// SourceSnapshot is immutable input for worker-side preparation. Its identity
// includes the document and display choice as well as the source revision.
type SourceSnapshot struct {
	version sourceVersion
	source  string
	final   bool
	// Only bodies from the same presentation may supply incremental work.
	earlier grid.Drawable
}

func (s SourceSnapshot) Revision() Revision { return s.version.revision }

// Text returns immutable complete source bytes, including any incomplete final UTF-8 sequence.
func (s SourceSnapshot) Text() string { return s.source }

// Final reports source EOF, not whether a final preparation has been accepted.
func (s SourceSnapshot) Final() bool { return s.final }

// Prepared transfers its passive result to the document on Accept. Renderers
// must stop mutating that result before returning it; there is no hidden second
// parse or renderer running on the UI goroutine.
type Prepared struct {
	version sourceVersion
	body    grid.Drawable
	err     error
}

// Prepare renders the complete snapshot, supplying the last compatible body
// for incremental rendering. It may run on a worker and changes no document state.
func (s SourceSnapshot) Prepare(ctx context.Context, render Renderer) Prepared {
	if err := context.Cause(ctx); err != nil {
		return Prepared{version: s.version, err: err}
	}
	body, err := checkedResult(render(ctx, s.source, s.earlier))
	return Prepared{version: s.version, body: body, err: err}
}

// Failed records a preparation that ended with err before producing a body, such
// as a refused or abandoned worker, so Accept can still settle this revision.
func (s SourceSnapshot) Failed(err error) Prepared {
	_, err = checkedResult(nil, err)
	return Prepared{version: s.version, err: err}
}

// DocumentChange describes one settled document version. Body is a read-only
// passive projection; it may not be mutated by subscribers or retained renderers.
type DocumentChange struct {
	Revision         Revision
	PreparedRevision Revision
	// BodyRevision advances for each accepted body, including a new rendering of unchanged source.
	BodyRevision Revision
	State        DocumentState
	Body         grid.Drawable
	SourceError  error
	PrepareError error
}

// Err reports both stages of this revision. A single cause is returned unchanged
// so callers can distinguish a bare cancellation from a failure that includes it.
func (c DocumentChange) Err() error {
	if c.SourceError == nil {
		return c.PrepareError
	}
	if c.PrepareError == nil {
		return c.SourceError
	}
	return errors.Join(c.SourceError, c.PrepareError)
}

// StreamDocument owns source, source revision, prepared content and finalization.
// It starts no goroutine. All methods other than SourceSnapshot.Prepare belong
// to one owner sequence; notifications may read, but cannot mutate the document.
// Construct it with NewStreamDocument; the zero value is not usable.
// A StreamDocument must not be copied after first use.
type StreamDocument struct {
	_            identity.NoCopy
	limit        int
	source       strings.Builder
	version      sourceVersion
	ended        bool
	sourceErr    error
	prepared     Prepared
	bodyRevision Revision
	notifying    bool
	listeners    []*documentListener
}

type documentListener struct{ fn func(DocumentChange) }

func NewStreamDocument(cfg StreamConfig) (*StreamDocument, error) {
	if cfg.MaxSourceBytes < 0 {
		return nil, errors.New("content: source byte budget cannot be negative")
	}
	return &StreamDocument{version: sourceVersion{owner: new(byte), revision: 1}, limit: cmp.Or(cfg.MaxSourceBytes, defaultMaxSourceBytes)}, nil
}

func (d *StreamDocument) assertMutable() {
	if d.notifying {
		panic("content: document mutation during notification")
	}
}

// Append atomically accepts the entire batch or refuses it. Network boundaries
// never finalize syntax and never cause an implicit language downgrade.
func (d *StreamDocument) Append(batch []byte) error {
	d.assertMutable()
	if d.ended {
		return ErrSourceClosed
	}
	if len(batch) == 0 {
		return nil
	}
	if len(batch) > d.limit-d.source.Len() {
		return ErrSourceLimit
	}
	_, _ = d.source.Write(batch)
	d.version.revision++
	d.notify()
	return nil
}

// End closes the source and creates a new revision, even for unchanged bytes.
// Final parsing may settle an incomplete UTF-8 sequence or unresolved syntax
// differently from a provisional preview. A source error retains useful content.
func (d *StreamDocument) End(cause error) error {
	d.assertMutable()
	if d.ended {
		return ErrSourceClosed
	}
	d.end(cause)
	d.notify()
	return nil
}

// Finish seals the source with its complete authoritative text. Over-budget
// input leaves the stream open. A corrected source revokes provisional work
// even before the final body arrives. Existing snapshots stay immutable.
func (d *StreamDocument) Finish(source string) error {
	d.assertMutable()
	if d.ended {
		return ErrSourceClosed
	}
	if len(source) > d.limit {
		return ErrSourceLimit
	}
	if source != d.source.String() {
		d.source.Reset()
		d.source.WriteString(source)
	}
	d.version.projection = new(byte)
	d.end(nil)
	d.notify()
	return nil
}

func (d *StreamDocument) end(cause error) {
	d.ended, d.sourceErr = true, cause
	d.version.revision++
}

// Abort settles a document that cannot complete final preparation. It closes an
// open source, records cause as the preparation failure, and publishes one final
// change with no body. An earlier End keeps its source cause. A nil cause means
// ErrInvalidResult. Repeated calls return the original settled outcome.
func (d *StreamDocument) Abort(cause error) DocumentChange {
	d.assertMutable()
	if !d.state().Settled() {
		if !d.ended {
			d.end(nil)
		}
		d.prepared = d.Snapshot().Failed(cause)
		d.bodyRevision++
		d.notify()
	}
	return d.Current()
}

// Snapshot shares an immutable prefix of the append-only source. New bytes
// extend the builder beyond this string, even when its backing allocation is reused.
func (d *StreamDocument) Snapshot() SourceSnapshot {
	snapshot := SourceSnapshot{version: d.version, source: d.source.String(), final: d.ended}
	if !d.projectionChanged() {
		snapshot.earlier = d.prepared.body
	}
	return snapshot
}

// Refresh and Finish revoke the old rendering as a base, even while it
// stays visible. Append and End can reuse work from an earlier revision.
func (d *StreamDocument) projectionChanged() bool {
	return d.version.projection != d.prepared.version.projection
}

// NeedsPreparation reports whether the current source or an explicit Refresh
// still needs a result. Refresh can request new work while the previous body
// remains visible and the source is already settled.
func (d *StreamDocument) NeedsPreparation() bool {
	state := d.state()
	return state == Preparing || state == Finalizing || d.projectionChanged()
}

// IsCurrent reports whether a snapshot targets the current source and display
// choice of this document. Older previews may still be accepted as progress.
func (d *StreamDocument) IsCurrent(snapshot SourceSnapshot) bool {
	return snapshot.version == d.version
}

// Refresh starts a new rendering of the current source, even after EOF.
// Use it when a display choice or external resource changes. It revokes
// outstanding preparations without changing the source, the visible body
// or its settlement. Preparation starts without the old body because even
// unchanged source can look different. Only Accept publishes the replacement.
func (d *StreamDocument) Refresh() SourceSnapshot {
	d.assertMutable()
	d.version.projection = new(byte)
	return d.Snapshot()
}

// Accept publishes a newer result for the current display choice. A preview
// can land as progress even after more source arrives. Only a result for
// the final revision settles the document. Refresh revokes older display
// choices even when their source revision still matches.
func (d *StreamDocument) Accept(prepared Prepared) error {
	d.assertMutable()
	if prepared.version.owner != d.version.owner {
		return ErrForeignPreparation
	}
	if prepared.version.projection != d.version.projection ||
		prepared.version.revision < d.prepared.version.revision || prepared.version == d.prepared.version {
		return ErrStalePreparation
	}
	d.prepared = prepared
	d.bodyRevision++
	d.notify()
	return nil
}

// Current returns the settled source and prepared-result projection without triggering work.
func (d *StreamDocument) Current() DocumentChange {
	return DocumentChange{
		Revision: d.version.revision, PreparedRevision: d.prepared.version.revision, State: d.state(), BodyRevision: d.bodyRevision,
		Body: d.prepared.body, SourceError: d.sourceErr, PrepareError: d.prepared.err,
	}
}

func (d *StreamDocument) state() DocumentState {
	if d.prepared.version.revision != d.version.revision {
		switch {
		case d.ended:
			return Finalizing
		case d.source.Len() > 0:
			return Preparing
		default:
			return Receiving
		}
	}
	switch {
	case !d.ended:
		return Receiving
	case d.prepared.body == nil:
		return Failed
	case d.sourceErr != nil || d.prepared.err != nil:
		return Partial
	default:
		return Final
	}
}

// Subscribe returns an idempotent owner-side cancellation function. Cancellation
// during notification is allowed and prevents later delivery in that turn.
func (d *StreamDocument) Subscribe(fn func(DocumentChange)) func() {
	d.assertMutable()
	if fn == nil {
		return func() {}
	}
	listener := &documentListener{fn: fn}
	d.listeners = append(d.listeners, listener)
	return func() {
		listener.fn = nil
		if !d.notifying {
			d.pruneListeners()
		}
	}
}

// pruneListeners drops cancelled listeners. Cancellation during notification
// defers it so the delivery loop never sees its slice shift.
func (d *StreamDocument) pruneListeners() {
	d.listeners = slices.DeleteFunc(d.listeners, func(l *documentListener) bool { return l.fn == nil })
}

func (d *StreamDocument) notify() {
	d.notifying = true
	defer func() {
		d.notifying = false
		d.pruneListeners()
	}()
	change := d.Current()
	// Install delivery in reverse so callbacks run in registration order, even
	// when a predecessor panics or exits its goroutine after the final transition.
	for _, listener := range slices.Backward(d.listeners) {
		defer func() {
			if listener.fn != nil {
				listener.fn(change)
			}
		}()
	}
}

var documentStateNames = [...]string{
	Receiving: "receiving", Preparing: "preparing", Finalizing: "finalizing",
	Final: "final", Partial: "partial", Failed: "failed",
}

// Settled reports that a result for the final source revision is available.
// The source stays closed. Refresh can still replace the displayed result.
func (s DocumentState) Settled() bool {
	return s == Final || s == Partial || s == Failed
}

func (s DocumentState) String() string { return enum.Name(documentStateNames[:], s, "DocumentState") }
