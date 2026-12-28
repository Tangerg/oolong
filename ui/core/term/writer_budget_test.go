package term_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestWriterBudgetIncludesInFlightAndReservesTeardown(t *testing.T) {
	destination := newBlocker()
	writer := term.NewWriter(term.WriterConfig{Destination: destination, MaxFrames: 2, MaxFrameBytes: 4, MaxPendingBytes: 5})
	t.Cleanup(func() { _ = writer.Close() })
	if limit := writer.MaxFrameBytes(); limit != 4 {
		t.Fatalf("frame byte limit = %d, want 4", limit)
	}
	if _, err := writer.Queue([]byte("abc")); err != nil {
		t.Fatalf("writer.Queue: %v", err)
	}
	if _, err := writer.Queue([]byte("de")); err != nil {
		t.Fatalf("writer.Queue: %v", err)
	}
	if sequence, err := writer.Queue([]byte("f")); sequence != 0 || !errors.Is(err, term.ErrQueueFull) {
		t.Fatalf("capacity sequence=%d error=%v", sequence, err)
	}
	if sequence, err := writer.Queue([]byte("large")); sequence != 0 || !errors.Is(err, term.ErrPayloadTooLarge) {
		t.Fatalf("payload sequence=%d error=%v", sequence, err)
	}
	if writer.Queued() != 2 || writer.Err() != nil {
		t.Fatal("recoverable refusal poisoned writer progress")
	}
	writer.CloseAdmission()
	sequence, err := writer.QueueControl([]byte("restore"))
	if err != nil || sequence != 3 {
		t.Fatalf("reserved control=%d, %v", sequence, err)
	}
	destination.releaseAll()
	testcheck.NoError(t, writer.Drain(time.Second))
	for _, want := range []string{"abc", "de", "restore"} {
		if got := string(<-destination.writes); got != want {
			t.Fatalf("output=%q want=%q", got, want)
		}
	}
	if writer.Written() != sequence {
		t.Fatal("control output overtook accepted data")
	}
}
