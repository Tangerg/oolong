package uitest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Run is a program started by a test. A Run must not be copied.
type Run struct {
	_      identity.NoCopy
	tb     testing.TB
	done   chan struct{}
	err    error
	joined bool
}

// Start runs a program, such as cfg.Run, with the context of the test. At the end of the
// test it waits for the program and fails the test if it returned an error.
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

func (r *Run) Done() <-chan struct{} { return r.done }

// Await receives from signal. It fails the test if the program returns first or if it takes
// too long. Call it on the test goroutine.
func Await[T any](r *Run, what string, signal <-chan T) T {
	r.tb.Helper()
	select {
	case value := <-signal:
		return value
	case <-r.done:
		// The program can have sent the value just before it returned.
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

// Wait waits for the program and fails the test if it returned an error. Call it on the
// test goroutine, before reading the results of the program.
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
