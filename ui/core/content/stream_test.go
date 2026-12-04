package content_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func plainRenderer(_ context.Context, source string) (grid.Drawable, error) {
	return text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of(source, grid.Style{})}}), nil
}

func newStream(t *testing.T, limit int) *content.StreamDocument {
	t.Helper()
	d, err := content.NewStreamDocument(content.StreamConfig{MaxSourceBytes: limit})
	testcheck.NoError(t, err)
	return d
}

func TestDocumentRejectsStaleAndForeignPreparations(t *testing.T) {
	d := newStream(t, 0)
	testcheck.NoError(t, d.Append([]byte("one")))
	old := d.Snapshot().Prepare(context.Background(), plainRenderer)
	testcheck.NoError(t, d.Append([]byte(" two")))
	if err := d.Accept(old); !errors.Is(err, content.ErrStalePreparation) {
		t.Fatal(err)
	}
	other := newStream(t, 0)
	testcheck.NoError(t, other.Append([]byte("first")))
	testcheck.NoError(t, other.Append([]byte("second")))
	if err := d.Accept(other.Snapshot().Prepare(context.Background(), plainRenderer)); !errors.Is(err, content.ErrStalePreparation) {
		t.Fatal(err)
	}
	current := d.Snapshot().Prepare(context.Background(), plainRenderer)
	testcheck.NoError(t, d.Accept(current))
	if err := d.Accept(current); !errors.Is(err, content.ErrAlreadyPrepared) {
		t.Fatal(err)
	}
}

func TestFinalizationRequiresFinalSourceRevisionAndKeepsPartialCause(t *testing.T) {
	d := newStream(t, 0)
	testcheck.NoError(t, d.Append([]byte("useful")))
	preview := d.Snapshot().Prepare(context.Background(), plainRenderer)
	testcheck.NoError(t, d.Accept(preview))
	cause := errors.New("source cancelled")
	testcheck.NoError(t, d.End(cause))
	if d.Current().State != content.Finalizing || d.Current().State.Settled() {
		t.Fatal("EOF reused provisional parse")
	}
	if err := d.Accept(preview); !errors.Is(err, content.ErrStalePreparation) {
		t.Fatal(err)
	}
	testcheck.NoError(t, d.Accept(d.Snapshot().Prepare(context.Background(), plainRenderer)))
	if d.Current().State != content.Partial || !d.Current().State.Settled() || !errors.Is(d.Current().SourceError, cause) {
		t.Fatalf("partial=%+v", d.Current())
	}
	if err := d.Append([]byte("late")); !errors.Is(err, content.ErrSourceClosed) {
		t.Fatal(err)
	}
}

func TestInitialPreparationSurvivesUntilTheNextResultIsAccepted(t *testing.T) {
	d := newStream(t, 0)
	body, cause := new(text.Block), errors.New("partial preview")
	initial := d.Snapshot().Prepare(t.Context(), func(context.Context, string) (grid.Drawable, error) {
		return body, cause
	})
	testcheck.NoError(t, d.Accept(initial))
	if err := d.Accept(initial); !errors.Is(err, content.ErrAlreadyPrepared) {
		t.Fatalf("duplicate initial result: %v", err)
	}
	testcheck.NoError(t, d.Append([]byte("next")))
	if got := d.Current(); got.State != content.Preparing || got.Revision != 1 || got.PreparedRevision != 0 || got.Body != body || !errors.Is(got.PrepareError, cause) {
		t.Fatalf("pending result: %+v", got)
	}
	testcheck.NoError(t, d.Accept(d.Snapshot().Prepare(t.Context(), plainRenderer)))
	if got := d.Current(); got.State != content.Receiving || got.PreparedRevision != 1 || got.Body == nil || got.Body == body || got.PrepareError != nil {
		t.Fatalf("replacement result: %+v", got)
	}
}

func TestRefusalAndSnapshotsPreserveAcceptedSource(t *testing.T) {
	d := newStream(t, 4)
	bytes := []byte("abc")
	testcheck.NoError(t, d.Append(bytes))
	snapshot := d.Snapshot()
	bytes[0] = 'x'
	if err := d.Append([]byte("de")); !errors.Is(err, content.ErrSourceLimit) {
		t.Fatal(err)
	}
	if d.Snapshot().Text() != "abc" || snapshot.Text() != "abc" || d.Snapshot().Revision() != snapshot.Revision() {
		t.Fatal("input ownership or rejected append changed source")
	}
	testcheck.NoError(t, d.Append([]byte("d")))
	if snapshot.Text() != "abc" {
		t.Fatal("old worker snapshot changed")
	}
}

func TestDocumentSubscriptionObservesSettledFactAndRevokes(t *testing.T) {
	d := newStream(t, 0)
	calls := 0
	var stop func()
	stop = d.Subscribe(func(change content.DocumentChange) {
		calls++
		if change.Revision != d.Current().Revision {
			t.Fatal("notification preceded settlement")
		}
		stop()
	})
	testcheck.NoError(t, d.Append([]byte("a")))
	testcheck.NoError(t, d.Append([]byte("b")))
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestDocumentNotificationsCannotCreateReentrantSourceOwner(t *testing.T) {
	d := newStream(t, 0)
	d.Subscribe(func(content.DocumentChange) {
		defer func() {
			if recover() == nil {
				t.Fatal("reentrant source mutation was allowed")
			}
		}()
		_ = d.Append([]byte("replacement"))
	})
	testcheck.NoError(t, d.Append([]byte("original")))
	if d.Snapshot().Text() != "original" {
		t.Fatal("reentrant mutation changed source")
	}
}

func TestRegistryPreparationKeepsDispatchAndDocumentIdentityTogether(t *testing.T) {
	renderFailure := errors.New("render stopped after readable output")
	calls := 0
	registry, err := content.New(content.Config{Bindings: []content.Binding{{Format: "text", Render: func(ctx context.Context, source string) (grid.Drawable, error) {
		calls++
		body, renderErr := plainRenderer(ctx, source)
		return body, errors.Join(renderErr, renderFailure)
	}}}})
	testcheck.NoError(t, err)
	document := newStream(t, 0)
	testcheck.NoError(t, document.Append([]byte("readable")))
	format := content.Format("text")
	render := func(ctx context.Context, source string) (grid.Drawable, error) {
		return registry.Render(ctx, format, source)
	}
	preview := document.Snapshot().Prepare(t.Context(), render)
	testcheck.NoError(t, document.End(nil))
	if err := document.Accept(preview); !errors.Is(err, content.ErrStalePreparation) {
		t.Fatalf("registry result bypassed final revision: %v", err)
	}
	testcheck.NoError(t, document.Accept(document.Snapshot().Prepare(t.Context(), render)))
	change := document.Current()
	if calls != 2 || change.State != content.Partial || change.Body == nil || !errors.Is(change.PrepareError, renderFailure) {
		t.Fatalf("partial dispatch was not preserved: calls=%d change=%+v", calls, change)
	}
	missing := newStream(t, 0)
	testcheck.NoError(t, missing.End(nil))
	format = "missing"
	testcheck.NoError(t, missing.Accept(missing.Snapshot().Prepare(t.Context(), render)))
	if missing.Current().State != content.Failed || !errors.Is(missing.Current().PrepareError, content.ErrUnknownFormat) {
		t.Fatal("unknown format did not settle as an explicit preparation failure")
	}
}

func TestInterruptedSubscriberDoesNotHideTheFinalResult(t *testing.T) {
	d := newStream(t, 32)
	testcheck.NoError(t, d.End(nil))
	var stop func()
	var final []string
	d.Subscribe(func(content.DocumentChange) { stop(); panic("subscriber") })
	stop = d.Subscribe(func(content.DocumentChange) { final = append(final, "cancelled") })
	d.Subscribe(func(change content.DocumentChange) {
		if change.State == content.Final {
			final = append(final, "final")
		}
	})
	func() {
		defer func() {
			if got := recover(); got != "subscriber" {
				t.Errorf("panic=%v", got)
			}
		}()
		_ = d.Accept(d.Snapshot().Prepare(t.Context(), plainRenderer))
	}()
	if len(final) != 1 || final[0] != "final" {
		t.Fatalf("remaining subscribers saw %v, document is %v", final, d.Current().State)
	}
}

func BenchmarkSnapshotOfLiveDocument(b *testing.B) {
	d, err := content.NewStreamDocument(content.StreamConfig{})
	testcheck.NoError(b, err)
	testcheck.NoError(b, d.Append(make([]byte, 1<<20)))
	b.ReportAllocs()
	for b.Loop() {
		if len(d.Snapshot().Text()) != 1<<20 {
			b.Fatal("snapshot lost source")
		}
	}
}

// A worker that never produced a body still settles the revision it was given,
// keeping both the source cause and its own failure; an empty failure is no result.
func TestFailedPreparationSettlesItsRevision(t *testing.T) {
	d := newStream(t, 0)
	testcheck.NoError(t, d.Append([]byte("partial")))
	stale := d.Snapshot().Failed(errors.New("late"))
	cause, refused := errors.New("source cancelled"), errors.New("worker refused")
	testcheck.NoError(t, d.End(cause))
	if err := d.Accept(stale); !errors.Is(err, content.ErrStalePreparation) {
		t.Fatal(err)
	}
	testcheck.NoError(t, d.Accept(d.Snapshot().Failed(refused)))
	current := d.Current()
	if current.State != content.Failed || !current.State.Settled() || !errors.Is(current.SourceError, cause) || !errors.Is(current.PrepareError, refused) {
		t.Fatalf("failed preparation settled as %+v", current)
	}
	other := newStream(t, 0)
	testcheck.NoError(t, other.Accept(other.Snapshot().Failed(nil)))
	if !errors.Is(other.Current().PrepareError, content.ErrInvalidResult) {
		t.Fatalf("an empty failure settled as %v", other.Current().PrepareError)
	}
}

func TestAbortPublishesOneFinalRevisionAndPreservesStageIdentity(t *testing.T) {
	for _, ended := range []bool{false, true} {
		d := newStream(t, 0)
		testcheck.NoError(t, d.Append([]byte("unfinished")))
		var sourceErr error
		if ended {
			sourceErr = errors.New("source disconnected")
			testcheck.NoError(t, d.End(sourceErr))
		}
		stale := d.Snapshot().Prepare(t.Context(), plainRenderer)
		var changes []content.DocumentChange
		d.Subscribe(func(change content.DocumentChange) { changes = append(changes, change) })
		result := d.Abort(context.Canceled)
		if result.State != content.Failed || result.Body != nil || result.PrepareError != context.Canceled || result.SourceError != sourceErr { //nolint:errorlint // The sole cause is retained verbatim.
			t.Fatalf("abort after EOF=%t: %+v", ended, result)
		}
		if ended {
			if !errors.Is(result.Err(), sourceErr) || !errors.Is(result.Err(), context.Canceled) {
				t.Errorf("lost a stage: %v", result.Err())
			}
		} else if result.Err() != context.Canceled { //nolint:errorlint // A single cancellation is distinguished from a joined failure.
			t.Errorf("single cancellation changed identity: %v", result.Err())
		}
		again := d.Abort(errors.New("late failure"))
		if len(changes) != 1 || changes[0] != result || again != result {
			t.Fatalf("terminal notifications=%+v repeated abort=%+v", changes, again)
		}
		if err := d.Accept(stale); err == nil {
			t.Fatal("a worker overwrote an aborted document")
		}
	}
}
