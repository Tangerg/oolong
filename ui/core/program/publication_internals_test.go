package program

import (
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type stuckWriter struct{ accepted int }

func (w *stuckWriter) Queue([]byte) (uint64, error)             { w.accepted++; return 1, nil }
func (*stuckWriter) Changes() <-chan struct{}                   { return nil }
func (*stuckWriter) Written() uint64                            { return 0 }
func (*stuckWriter) WrittenAt(time.Time) (uint64, uint64, bool) { return 0, 0, false }
func (*stuckWriter) Err() error                                 { return nil }
func (*stuckWriter) Drain(time.Duration) error                  { return nil }

type refusingWriter struct {
	stuckWriter
	cause error
}

func (w *refusingWriter) Queue([]byte) (uint64, error) { w.accepted++; return 0, w.cause }
func (w *refusingWriter) Err() error                   { return w.cause }

func TestRefusedFrameReportsTheAdmissionCauseAndEndsPublication(t *testing.T) {
	cause := errors.New("transport closed")
	w := &refusingWriter{cause: cause}
	p := &program{writer: w}
	if sequence, err := p.queue([]byte("refused"), publication.Batch{}); sequence != 0 || !errors.Is(err, cause) {
		t.Fatalf("refusal lost its cause: sequence=%d error=%v", sequence, err)
	}
	if _, err := p.queue([]byte("late"), publication.Batch{}); !errors.Is(err, ErrDisplayFailed) || w.accepted != 1 || p.queued != 0 {
		t.Fatalf("refusal advanced publication: calls=%d queued=%d error=%v", w.accepted, p.queued, err)
	}
}

func TestNoFrameIsPublishedAfterTheSequenceContractBreaks(t *testing.T) {
	writer := &stuckWriter{}
	p := &program{writer: writer}

	if _, err := p.queue([]byte("first"), publication.Batch{}); err != nil {
		t.Fatalf("the first frame was refused: %v", err)
	}
	if _, err := p.queue([]byte("second"), publication.Batch{}); !errors.Is(err, ErrInvalidFrameSequence) {
		t.Fatalf("a repeated sequence gave %v, want ErrInvalidFrameSequence", err)
	}
	accepted := writer.accepted

	if _, err := p.queue([]byte("third"), publication.Batch{}); !errors.Is(err, ErrDisplayFailed) {
		t.Fatalf("publishing after the failure gave %v, want ErrDisplayFailed", err)
	}
	if writer.accepted != accepted {
		t.Fatalf("%d frames reached the writer after it was known unusable", writer.accepted-accepted)
	}
}

type contractWriter struct {
	stuckWriter
	admit func() (uint64, error)
}

func (w *contractWriter) Queue([]byte) (uint64, error) { return w.admit() }

func TestInterruptedOrContradictoryAdmissionSettlesOnlyTheAttemptedPrefixAsUnknown(t *testing.T) {
	for _, outcome := range []string{"zero", "duplicate", "sequence and error", "panic", "Goexit"} {
		t.Run(outcome, func(t *testing.T) {
			pub, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0)})
			testcheck.NoError(t, err)
			one, err := pub.TryPublish(permanentLine("possibly written"))
			testcheck.NoError(t, err)
			batch := pub.Prepare()
			two, err := pub.TryPublish(permanentLine("never attempted"))
			testcheck.NoError(t, err)
			w := &contractWriter{admit: func() (uint64, error) {
				switch outcome {
				case "panic":
					panic("broken transport")
				case "Goexit":
					runtime.Goexit()
					return 0, nil
				case "sequence and error":
					return 2, errors.New("ambiguous result")
				case "duplicate":
					return 1, nil
				default:
					return 0, nil
				}
			}}
			p := &program{writer: w, queued: 1, inline: &inlineBlock{publisher: pub}}
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() { _ = recover() }()
				_, _ = p.queue([]byte("output"), batch)
			}()
			<-done
			if !p.outputFailed || one.Snapshot().State != publication.UnknownPartial || two.Snapshot().State != publication.Failed {
				t.Fatalf("output failed=%t attempted=%+v remaining=%+v", p.outputFailed, one.Snapshot(), two.Snapshot())
			}
		})
	}
}
