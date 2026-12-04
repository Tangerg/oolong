package uitest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Run observes one program started by a test. A Run must not be copied.
type Run struct {
	_      identity.NoCopy
	tb     testing.TB
	done   chan struct{}
	err    error
	joined bool
}

// Start runs a program under the test's context and joins it during cleanup.
// Pass cfg.Run. After sending quit, call Wait before inspecting the program's results.
func Start(tb testing.TB, run func(context.Context) error) *Run {
	tb.Helper()
	ctx := tb.Context()
	r := &Run{tb: tb, done: make(chan struct{}), err: errors.New("program goroutine exited without returning")}
	go func() {
		defer close(r.done)
		r.err = run(ctx)
	}()
	tb.Cleanup(r.Wait)
	return r
}

// Done closes when the program returns, including when construction fails.
func (r *Run) Done() <-chan struct{} { return r.done }

// Await receives a value or closure from signal on the owning test goroutine.
// It reports the program's exit if the signal never arrived, and bounds a stalled wait.
func Await[T any](r *Run, what string, signal <-chan T) T {
	r.tb.Helper()
	select {
	case value := <-signal:
		return value
	case <-r.done:
		// The program can publish a final value just before exiting.
		select {
		case value := <-signal:
			return value
		default:
		}
		r.Wait()
		r.tb.Fatalf("uitest: program exited before %s", what)
	case <-time.After(assertionTimeout):
		r.tb.Fatalf("uitest: timed out waiting for %s", what)
	}
	var zero T
	return zero
}

// Wait requires a successful exit on the owning test goroutine. Repeated waits observe the same exit.
func (r *Run) Wait() {
	r.tb.Helper()
	if r.joined {
		return
	}
	select {
	case <-r.done:
		r.joined = true
		if r.err != nil {
			r.tb.Fatalf("uitest: program ended: %v", r.err)
		}
	case <-time.After(assertionTimeout):
		r.tb.Fatal("uitest: timed out waiting for program exit")
	}
}
