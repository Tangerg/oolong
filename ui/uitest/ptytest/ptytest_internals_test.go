package ptytest

// Tests of what this package keeps to itself.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestATranscriptIsSafeToReadWhileItGrows(t *testing.T) {
	tr := newTranscript(Size{Cols: defaultColumns, Rows: defaultRows})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 200 {
			tr.append([]byte{byte('a' + i%26)})
		}
	}()
	for range 200 {
		_ = tr.Bytes()
	}
	<-done
	if len(tr.Bytes()) != 200 {
		t.Fatalf("captured %d bytes, want 200", len(tr.Bytes()))
	}
}

func TestWaitForReturnsOnceEveryTokenHasArrived(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := newTranscript(Size{Cols: defaultColumns, Rows: defaultRows})
		go func() {
			time.Sleep(10 * time.Millisecond)
			tr.append([]byte("first "))
			time.Sleep(10 * time.Millisecond)
			tr.append([]byte("second"))
		}()
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		if err := tr.WaitFor(ctx, "first", "second"); err != nil {
			t.Fatalf("waiting for both: %v", err)
		}
	})
}

func TestWaitForGivesUpAndSaysWhatItNeverSaw(t *testing.T) {
	tr := newTranscript(Size{Cols: defaultColumns, Rows: defaultRows})
	tr.append([]byte("only this"))

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	err := tr.WaitFor(ctx, "only", "missing")
	if err == nil {
		t.Fatal("waiting for something that never came did not fail")
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("the failure was %q, want it to name the token that never came", err)
	}
	if strings.Contains(err.Error(), `"only"`) {
		t.Fatalf("the failure was %q, want it to name only what was missing", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the failure does not unwrap to a deadline: %v", err)
	}
}

func TestWaitForPreservesTheContextsCause(t *testing.T) {
	tr := newTranscript(Size{Cols: defaultColumns, Rows: defaultRows})
	want := errors.New("the surrounding test stopped")
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(want)

	err := tr.WaitFor(ctx, "missing")
	if !errors.Is(err, want) {
		t.Fatalf("waiting with a cause gave %v, want %v", err, want)
	}
}

func TestSizesThatATerminalCannotReportAreRefused(t *testing.T) {
	// Zero is refused at the door: a terminal collapsed to no size is a state a
	// test never means to ask for and always struggles to diagnose.
	for _, bad := range []Size{{0, 24}, {80, 0}, {-1, 24}, {1 << 20, 24}} {
		if _, _, err := bad.dims(); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
	if _, _, err := (Size{80, 24}).dims(); err != nil {
		t.Errorf("a normal size was refused: %v", err)
	}
}

func TestTheTranscriptIsAStringByteForByte(t *testing.T) {
	tr := newTranscript(Size{Cols: defaultColumns, Rows: defaultRows})
	tr.append([]byte("\x1b[0m\xff"))
	if got := tr.String(); got != "\x1b[0m\xff" {
		t.Fatalf("= %q, want the bytes unchanged", got)
	}
	if !strings.Contains(tr.String(), "\x1b[0m") {
		t.Fatal("an escape sequence did not survive the round trip")
	}
}

func TestATranscriptScreenUsesOneConcurrentSnapshot(t *testing.T) {
	tr := newTranscript(Size{Cols: 8, Rows: 1})
	tr.append([]byte("first"))
	screen, err := tr.Screen()
	testcheck.NoError(t, err)
	tr.append([]byte(" later"))
	if got := strings.TrimRight(screen.Rows()[0], " "); got != "first" {
		t.Fatalf("snapshot changed after more output arrived: %q", got)
	}
}

func TestMissingTokenErrorQuotesTerminalCommands(t *testing.T) {
	tr := newTranscript(Size{Cols: defaultColumns, Rows: defaultRows})
	tr.append([]byte("\x1b]52;c;RXhhbXBsZQ==\x07"))
	tr.finish(nil)
	err := tr.WaitFor(t.Context(), "absent")
	if err == nil || strings.ContainsAny(err.Error(), "\x1b\x07") || !strings.Contains(err.Error(), `\x1b]52`) {
		t.Fatalf("diagnostic = %q", err)
	}
}
