package term_test

import (
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// extent is an answer of WrittenAt.
type extent struct {
	written, begun uint64
	known          bool
}

func checkWrittenAt(t *testing.T, writer *term.Writer, at time.Time, want extent) {
	t.Helper()
	written, begun, known := writer.WrittenAt(at)
	if got := (extent{written, begun, known}); got != want {
		t.Fatalf("the output had come to %+v, want %+v", got, want)
	}
}

func TestWrittenAtCannotOrderInputAndAWriteAtOneInstant(t *testing.T) {
	for _, beforeWrite := range []bool{false, true} {
		name := "input after write"
		if beforeWrite {
			name = "input before write"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				writer := term.NewWriter(term.WriterConfig{Destination: io.Discard})
				defer func() {
					if err := writer.Close(); err != nil {
						t.Errorf("writer.Close: %v", err)
					}
				}()
				checkWrittenAt(t, writer, time.Now(), extent{})
				time.Sleep(time.Nanosecond)
				if _, err := writer.Queue([]byte("first")); err != nil {
					t.Fatalf("writer.Queue: %v", err)
				}
				testcheck.NoError(t, writer.Drain(time.Second))
				time.Sleep(time.Nanosecond)
				arrival := time.Now()
				if _, err := writer.Queue([]byte("second")); err != nil {
					t.Fatalf("writer.Queue: %v", err)
				}
				testcheck.NoError(t, writer.Drain(time.Second))
				if !beforeWrite {
					arrival = time.Now()
				}
				checkWrittenAt(t, writer, arrival, extent{1, 2, true})
				time.Sleep(time.Nanosecond)
				checkWrittenAt(t, writer, time.Now(), extent{2, 2, true})
			})
		})
	}
}

func TestWrittenAtRetainsOnlyProvableBoundedHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		destination := newBlocker()
		writer := term.NewWriter(term.WriterConfig{Destination: destination, CompletionHistory: 2})
		defer func() {
			destination.releaseAll()
			if err := writer.Close(); err != nil {
				t.Errorf("writer.Close: %v", err)
			}
		}()
		var completed []time.Time
		for index, payload := range []string{"first", "second", "third"} {
			time.Sleep(time.Millisecond)
			sequence, err := writer.Queue([]byte(payload))
			testcheck.NoError(t, err)
			synctest.Wait()
			time.Sleep(time.Millisecond)
			during, writing := time.Now(), extent{sequence - 1, sequence, true}
			checkWrittenAt(t, writer, during, writing)
			if index == 1 {
				checkWrittenAt(t, writer, completed[0], extent{1, 1, true})
			}

			// The completion must not have the same time as during.
			time.Sleep(time.Millisecond)
			destination.release <- struct{}{}
			testcheck.NoError(t, writer.Drain(time.Second))
			time.Sleep(time.Millisecond)
			completed = append(completed, time.Now())
			checkWrittenAt(t, writer, completed[index], extent{sequence, sequence, true})
			checkWrittenAt(t, writer, during, writing)
			if index == 1 {
				checkWrittenAt(t, writer, completed[0], extent{1, 1, true})
			}
		}
		checkWrittenAt(t, writer, completed[0], extent{})
		checkWrittenAt(t, writer, completed[1], extent{2, 2, true})
	})
}

func TestWrittenNowObservesCompletionWithoutClockAdvance(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		destination := newBlocker()
		writer := newTestWriter(t, destination)
		defer destination.releaseAll()
		instant := time.Now()
		if sequence, settled := writer.WrittenNow(); sequence != 0 || !settled {
			t.Fatalf("new writer prefix = (%d, %t)", sequence, settled)
		}
		sequence, err := writer.Queue([]byte("frame"))
		testcheck.NoError(t, err)
		synctest.Wait()
		if got, settled := writer.WrittenNow(); got != 0 || settled {
			t.Fatalf("incomplete frame certified prefix (%d, %t)", got, settled)
		}
		destination.release <- struct{}{}
		testcheck.NoError(t, writer.Drain(time.Second))
		if got, settled := writer.WrittenNow(); got != sequence || !settled {
			t.Fatalf("completed frame certified prefix (%d, %t), want (%d, true)", got, settled, sequence)
		}
		if !time.Now().Equal(instant) {
			t.Fatal("test advanced the clock before observing completion")
		}
		checkWrittenAt(t, writer, instant, extent{})
	})
}
