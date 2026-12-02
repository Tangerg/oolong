package content

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/enum"
	"github.com/Tangerg/oolong/ui/internal/known"
)

// Source and preparation errors preserve the failed stage without advancing it.
var (
	ErrSourceClosed     = errors.New("content: source already ended")
	ErrSourceLimit      = errors.New("content: source exceeds its byte budget")
	ErrStalePreparation = errors.New("content: preparation does not match the current source")
	ErrAlreadyPrepared  = errors.New("content: revision already prepared")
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

type sourceVersion struct {
	owner    *byte
	revision Revision
}

// SourceSnapshot is immutable input for worker-side preparation. Its identity
// prevents an equal revision from another document being accepted accidentally.
type SourceSnapshot struct {
	version sourceVersion
	format  Format
	source  string
	final   bool
}

func (s SourceSnapshot) Revision() Revision { return s.version.revision }

func (s SourceSnapshot) Format() Format { return s.format }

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

// Prepare renders this complete snapshot and may run on a worker; it changes no document state.
func (s SourceSnapshot) Prepare(ctx context.Context, render Renderer) Prepared {
	result := Prepared{version: s.version}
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
	return Prepared{version: s.version, err: err}
}

// Prepare selects the registered renderer and binds its result to this exact document revision.
func (r *Registry) Prepare(ctx context.Context, source SourceSnapshot) Prepared {
	body, err := r.Render(ctx, source.format, source.source)
	return Prepared{version: source.version, body: body, err: err}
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
	noCopy    noCopy
	cfg       StreamConfig
	source    strings.Builder
	version   sourceVersion
	ended     bool
	sourceErr error
	// prepared is the revision body and prepareErr belong to, once any is accepted.
	prepared   known.Value[Revision]
	body       grid.Drawable
	prepareErr error
	notifying  bool
	listeners  []*documentListener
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
	cfg.MaxSourceBytes = cmp.Or(cfg.MaxSourceBytes, defaultMaxSourceBytes)
	cfg.Format = format
	return &StreamDocument{version: sourceVersion{owner: new(byte)}, cfg: cfg}, nil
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
	if len(batch) > d.cfg.MaxSourceBytes-d.source.Len() {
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
	d.ended, d.sourceErr = true, cause
	d.version.revision++
	d.notify()
	return nil
}

// Snapshot shares an immutable prefix of the append-only source. New bytes
// extend the builder beyond this string, even when its backing allocation is reused.
func (d *StreamDocument) Snapshot() SourceSnapshot {
	return SourceSnapshot{version: d.version, format: d.cfg.Format, source: d.source.String(), final: d.ended}
}

// Accept transfers a result prepared for the current version of this document.
// End starts a new version, so a preview cannot settle a final document.
func (d *StreamDocument) Accept(prepared Prepared) error {
	d.assertMutable()
	if prepared.version != d.version {
		return ErrStalePreparation
	}
	if known.Is(d.prepared, d.version.revision) {
		return ErrAlreadyPrepared
	}
	d.body, d.prepareErr, d.prepared = prepared.body, prepared.err, known.Of(d.version.revision)
	d.notify()
	return nil
}

// Current returns the settled source and prepared-result projection without triggering work.
func (d *StreamDocument) Current() DocumentChange {
	prepared, _ := d.prepared.Get()
	return DocumentChange{
		Revision: d.version.revision, PreparedRevision: prepared, State: d.state(),
		Body: d.body, SourceError: d.sourceErr, PrepareError: d.prepareErr,
	}
}

func (d *StreamDocument) state() DocumentState {
	if !known.Is(d.prepared, d.version.revision) {
		switch {
		case d.ended:
			return Finalizing
		case d.version.revision > 0:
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
