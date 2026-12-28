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

var (
	ErrSourceClosed       = errors.New("content: source already ended")
	ErrSourceLimit        = errors.New("content: source exceeds its byte budget")
	ErrStalePreparation   = errors.New("content: preparation was superseded or already accepted")
	ErrForeignPreparation = errors.New("content: preparation belongs to another document")
)

// Revision numbers the versions of one document's source. The empty source is 1, and
// zero means that no preparation was accepted.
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

// StreamConfig limits the source a document holds. Zero means the default.
type StreamConfig struct {
	MaxSourceBytes int
}

type sourceVersion struct {
	document     *documentID
	revision     Revision
	presentation *presentationID
}

// documentID identifies a document without keeping it alive.
type documentID struct{ _ byte }

// presentationID lasts until the same source has to be prepared again.
type presentationID struct{ _ byte }

// SourceSnapshot is one immutable version of a document's source. It may be prepared
// on any goroutine.
type SourceSnapshot struct {
	version sourceVersion
	source  string
	final   bool
	earlier grid.Drawable
}

func (s SourceSnapshot) Revision() Revision { return s.version.revision }

// Text may end inside a UTF-8 character.
func (s SourceSnapshot) Text() string { return s.source }

// Final reports whether the source has ended.
func (s SourceSnapshot) Final() bool { return s.final }

// Prepared is a rendering for [StreamDocument.Accept]. Nothing may change its body.
type Prepared struct {
	version sourceVersion
	body    grid.Drawable
	err     error
}

// Prepare renders the snapshot, giving render the body of an earlier revision if it
// can still be reused.
func (s SourceSnapshot) Prepare(ctx context.Context, render Renderer) Prepared {
	if err := context.Cause(ctx); err != nil {
		return Prepared{version: s.version, err: err}
	}
	body, err := checkedResult(render(ctx, s.source, s.earlier))
	return Prepared{version: s.version, body: body, err: err}
}

// Failed is a preparation that ended with err and no body.
func (s SourceSnapshot) Failed(err error) Prepared {
	_, err = checkedResult(nil, err)
	return Prepared{version: s.version, err: err}
}

// DocumentChange describes one version of a document. Its body is read-only.
type DocumentChange struct {
	Revision         Revision
	PreparedRevision Revision
	// BodyRevision advances for each accepted body, also for unchanged source.
	BodyRevision Revision
	State        DocumentState
	Body         grid.Drawable
	SourceError  error
	PrepareError error
}

// Err joins the source and preparation errors. A single one is returned unchanged.
func (c DocumentChange) Err() error {
	if c.SourceError == nil {
		return c.PrepareError
	}
	if c.PrepareError == nil {
		return c.SourceError
	}
	return errors.Join(c.SourceError, c.PrepareError)
}

// StreamDocument holds a growing source and its latest rendering. It starts no
// goroutine and belongs to one; only [SourceSnapshot.Prepare] may run elsewhere.
// Changing the document inside a notification panics. Create it with
// [NewStreamDocument]. It must not be copied after first use.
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
	return &StreamDocument{version: sourceVersion{document: new(documentID), revision: 1}, limit: cmp.Or(cfg.MaxSourceBytes, defaultMaxSourceBytes)}, nil
}

func (d *StreamDocument) assertMutable() {
	if d.notifying {
		panic("content: document mutation during notification")
	}
}

// Append takes the whole batch or none of it. A batch may end anywhere, even inside a
// UTF-8 character.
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

// End closes the source, with a cause if it ended early. This makes a new revision even
// without new bytes, because the end can settle syntax that was provisional.
func (d *StreamDocument) End(cause error) error {
	d.assertMutable()
	if d.ended {
		return ErrSourceClosed
	}
	d.end(cause)
	d.notify()
	return nil
}

// Finish closes the source with its complete text in place of what was appended.
// Preparations of the appended source are no longer accepted. A text over the limit
// leaves the source open.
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
	d.version.presentation = new(presentationID)
	d.end(nil)
	d.notify()
	return nil
}

func (d *StreamDocument) end(cause error) {
	d.ended, d.sourceErr = true, cause
	d.version.revision++
}

// Abort settles a document whose final preparation cannot complete. It closes an open
// source and publishes a final change without a body, with cause or [ErrInvalidResult]
// as its error. A settled document stays as it is.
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

func (d *StreamDocument) Snapshot() SourceSnapshot {
	snapshot := SourceSnapshot{version: d.version, source: d.source.String(), final: d.ended}
	if !d.presentationChanged() {
		snapshot.earlier = d.prepared.body
	}
	return snapshot
}

// A revoked rendering may stay visible, but nothing may be built on it.
func (d *StreamDocument) presentationChanged() bool {
	return d.version.presentation != d.prepared.version.presentation
}

// NeedsPreparation reports whether the current source or a Refresh waits for a result.
func (d *StreamDocument) NeedsPreparation() bool {
	state := d.state()
	return state == Preparing || state == Finalizing || d.presentationChanged()
}

// IsCurrent reports whether nothing changed since snapshot. Accept also takes older
// snapshots of the same presentation.
func (d *StreamDocument) IsCurrent(snapshot SourceSnapshot) bool {
	return snapshot.version == d.version
}

// Refresh starts a new presentation of the same source, for a display choice or a
// resource that changed. Earlier preparations are no longer accepted. The visible body
// stays until Accept replaces it.
func (d *StreamDocument) Refresh() SourceSnapshot {
	d.assertMutable()
	d.version.presentation = new(presentationID)
	return d.Snapshot()
}

// Accept publishes a preparation unless a newer one was accepted or its presentation
// was replaced. The source may have grown since. Only a preparation of the final
// revision settles the document.
func (d *StreamDocument) Accept(prepared Prepared) error {
	d.assertMutable()
	if prepared.version.document != d.version.document {
		return ErrForeignPreparation
	}
	if prepared.version.presentation != d.version.presentation ||
		prepared.version.revision < d.prepared.version.revision || prepared.version == d.prepared.version {
		return ErrStalePreparation
	}
	d.prepared = prepared
	d.bodyRevision++
	d.notify()
	return nil
}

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

// Subscribe calls fn after every change until the returned function is called, which
// may happen inside fn.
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

// Canceling inside a notification leaves this to the end of the delivery loop.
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
	// Deferred in reverse, the listeners run in order even when one panics or exits the
	// goroutine.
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

// Settled reports whether the final revision has a result. Refresh can still replace
// the body.
func (s DocumentState) Settled() bool {
	return s == Final || s == Partial || s == Failed
}

func (s DocumentState) String() string { return enum.Name(documentStateNames[:], s, "DocumentState") }
