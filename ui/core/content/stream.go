package content

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/counter"
	"github.com/Tangerg/oolong/ui/internal/enum"
)

// Source and preparation errors preserve the failed stage without advancing it.
var (
	ErrSourceClosed       = errors.New("content: source already ended")
	ErrSourceLimit        = errors.New("content: source exceeds its byte budget")
	ErrStalePreparation   = errors.New("content: preparation does not match the current source")
	ErrAlreadyPrepared    = errors.New("content: revision already prepared")
	errRevisionsExhausted = errors.New("content: revisions exhausted")
)

// Revision identifies one immutable source version within its document.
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
	Format         Format
	MaxSourceBytes int
}

// SourceSnapshot is immutable input for worker-side preparation. Its identity
// prevents an equal revision from another document being accepted accidentally.
type SourceSnapshot struct {
	owner    *byte
	revision Revision
	format   Format
	source   string
	final    bool
}

func (s SourceSnapshot) Revision() Revision { return s.revision }

func (s SourceSnapshot) Format() Format { return s.format }

// Text returns immutable complete source bytes, including any incomplete final UTF-8 sequence.
func (s SourceSnapshot) Text() string { return s.source }

// Final reports source EOF, not whether a final preparation has been accepted.
func (s SourceSnapshot) Final() bool { return s.final }

// Prepared transfers its passive result to the document on Accept. Renderers
// must stop mutating that result before returning it; there is no hidden second
// parse or renderer running on the UI goroutine.
type Prepared struct {
	source SourceSnapshot
	body   grid.Drawable
	err    error
}

// Prepare renders this complete snapshot and may run on a worker; it changes no document state.
func (s SourceSnapshot) Prepare(ctx context.Context, render Renderer) Prepared {
	result := Prepared{source: s}
	if err := context.Cause(ctx); err != nil {
		result.err = err
		return result
	}
	if render == nil {
		result.err = ErrUnknownFormat
		return result
	}
	result.body, result.err = checkedResult(render(ctx, s.source))
	return result
}

// Failed records a preparation that ended with err before producing a body, such
// as a refused or abandoned worker, so Accept can still settle this revision.
func (s SourceSnapshot) Failed(err error) Prepared {
	_, err = checkedResult(nil, err)
	return Prepared{source: s, err: err}
}

// Prepare selects the registered renderer and binds its result to this exact document revision.
func (r *Registry) Prepare(ctx context.Context, source SourceSnapshot) Prepared {
	body, err := r.Render(ctx, source.format, source.source)
	return Prepared{source: source, body: body, err: err}
}

// DocumentChange describes one settled document version. Body is a read-only
// passive projection; it may not be mutated by subscribers or retained renderers.
type DocumentChange struct {
	Revision         Revision
	PreparedRevision Revision
	State            DocumentState
	Body             grid.Drawable
	SourceError      error
	PrepareError     error
}

// Publishable reports a final result; publishing Partial still requires an explicit retention policy.
func (c DocumentChange) Publishable() bool {
	return c.State == Final || c.State == Partial
}

// StreamDocument owns source, source revision, prepared content and finalization.
// It starts no goroutine. All methods other than SourceSnapshot.Prepare belong
// to one owner sequence; notifications may read, but cannot mutate the document.
// Construct it with NewStreamDocument; the zero value is not usable.
// A StreamDocument must not be copied after first use.
type StreamDocument struct {
	noCopy           noCopy
	id               *byte
	cfg              StreamConfig
	source           strings.Builder
	revision         Revision
	ended            bool
	sourceErr        error
	preparedRevision Revision
	body             grid.Drawable
	prepareErr       error
	notifying        bool
	listeners        []*documentListener
}

type noCopy struct{}

func (*noCopy) Lock()   {}
func (*noCopy) Unlock() {}

type documentListener struct{ fn func(DocumentChange) }

func NewStreamDocument(cfg StreamConfig) (*StreamDocument, error) {
	format, err := cfg.Format.canonical()
	if err != nil {
		return nil, err
	}
	if cfg.MaxSourceBytes < 0 {
		return nil, errors.New("content: source byte budget cannot be negative")
	}
	if cfg.MaxSourceBytes == 0 {
		cfg.MaxSourceBytes = defaultMaxSourceBytes
	}
	cfg.Format = format
	return &StreamDocument{id: new(byte), cfg: cfg}, nil
}

func (d *StreamDocument) assertMutable() {
	if d == nil || d.id == nil {
		panic("content: uninitialized stream document")
	}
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
	if len(batch) > d.cfg.MaxSourceBytes-d.source.Len() {
		return ErrSourceLimit
	}
	if !d.hasNextRevision() {
		return errRevisionsExhausted
	}
	_, _ = d.source.Write(batch)
	d.revision++
	d.notify()
	return nil
}

func (d *StreamDocument) hasNextRevision() bool {
	_, ok := counter.Next(d.revision)
	return ok
}

// End closes the source and creates a new revision, even for unchanged bytes.
// Final parsing may settle an incomplete UTF-8 sequence or unresolved syntax
// differently from a provisional preview. A source error retains useful content.
func (d *StreamDocument) End(cause error) error {
	d.assertMutable()
	if d.ended {
		return ErrSourceClosed
	}
	if !d.hasNextRevision() {
		return errRevisionsExhausted
	}
	d.ended, d.sourceErr = true, cause
	d.revision++
	d.notify()
	return nil
}

// Snapshot shares an immutable prefix of the append-only source. New bytes
// extend the builder beyond this string, even when its backing allocation is reused.
func (d *StreamDocument) Snapshot() SourceSnapshot {
	if d == nil {
		return SourceSnapshot{}
	}
	return SourceSnapshot{owner: d.id, revision: d.revision, format: d.cfg.Format, source: d.source.String(), final: d.ended}
}

// Accept transfers a prepared result only when identity, revision and EOF still match.
func (d *StreamDocument) Accept(prepared Prepared) error {
	d.assertMutable()
	if prepared.source.owner != d.id || prepared.source.revision != d.revision || prepared.source.final != d.ended {
		return ErrStalePreparation
	}
	if d.preparedCurrent() {
		return ErrAlreadyPrepared
	}
	d.body, d.prepareErr, d.preparedRevision = prepared.body, prepared.err, d.revision
	d.notify()
	return nil
}

// preparedCurrent reports whether the current revision has an accepted
// preparation. An accepted result always carries a body or an error, which is
// what distinguishes a prepared revision zero from no preparation at all.
func (d *StreamDocument) preparedCurrent() bool {
	return d.preparedRevision == d.revision && (d.body != nil || d.prepareErr != nil)
}

// Current returns the settled source and prepared-result projection without triggering work.
func (d *StreamDocument) Current() DocumentChange {
	if d == nil {
		return DocumentChange{State: Receiving}
	}
	return DocumentChange{
		Revision: d.revision, PreparedRevision: d.preparedRevision, State: d.state(),
		Body: d.body, SourceError: d.sourceErr, PrepareError: d.prepareErr,
	}
}

func (d *StreamDocument) state() DocumentState {
	if !d.preparedCurrent() {
		switch {
		case d.ended:
			return Finalizing
		case d.revision > 0:
			return Preparing
		default:
			return Receiving
		}
	}
	switch {
	case !d.ended:
		return Receiving
	case d.body == nil:
		return Failed
	case d.sourceErr != nil || d.prepareErr != nil:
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

func (s DocumentState) String() string { return enum.Name(documentStateNames[:], s, "DocumentState") }
