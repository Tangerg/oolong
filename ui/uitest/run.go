package uitest

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Start runs a program under the test's context and joins it during cleanup.
// Pass cfg.Run. After sending a quit event, call the returned function on the
// test goroutine to require a successful exit before inspecting the result.
func Start(tb testing.TB, run func(context.Context) error) func() {
	tb.Helper()
	ctx := tb.Context()
	done := make(chan struct{})
	err := errors.New("program goroutine exited without returning")
	go func() {
		defer close(done)
		err = run(ctx)
	}()
	joined := false
	wait := func() {
		tb.Helper()
		if joined {
			return
		}
		select {
		case <-done:
			joined = true
			if err != nil {
				tb.Fatalf("uitest: program ended: %v", err)
			}
		case <-time.After(assertionTimeout):
			tb.Fatal("uitest: timed out waiting for program exit")
		}
	}
	tb.Cleanup(wait)
	return wait
}
