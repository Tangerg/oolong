//go:build unix

package term

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestRepeatedWakesReturnInputToItsNextOwner(t *testing.T) {
	input, source, err := os.Pipe()
	testcheck.NoError(t, err)
	defer func() { _ = input.Close(); _ = source.Close() }()
	w, err := newInputReader(int(input.Fd()))
	testcheck.NoError(t, err)
	defer w.close()
	for _, count := range []int{1, 32} {
		_, err = source.WriteString("x")
		testcheck.NoError(t, err)
		for range count {
			testcheck.NoError(t, w.wake())
		}
		if ready, waitErr := w.wait(); waitErr != nil || ready {
			t.Fatalf("after %d wakes, input won: ready=%t, err=%v", count, ready, waitErr)
		}
		if result := w.read(input, new(writeHistory)); result.err != nil || string(result.data) != "x" {
			t.Fatalf("next owner got %q, %v", result.data, result.err)
		}
	}
	testcheck.NoError(t, w.stop())
	testcheck.NoError(t, w.wake())
	_, err = source.WriteString("y")
	testcheck.NoError(t, err)
	for range 2 {
		if ready, waitErr := w.wait(); waitErr != nil || ready {
			t.Fatalf("shutdown yielded input: ready=%t err=%v", ready, waitErr)
		}
	}
}

func TestWakeFailureRefusesHandoverBeforeWaiting(t *testing.T) {
	readOnly, err := os.Open(os.DevNull)
	testcheck.NoError(t, err)
	defer func() { _ = readOnly.Close() }()
	terminal := &Terminal{inputReader: &inputReader{out: int(readOnly.Fd())}}
	if parkErr := terminal.park(make(chan struct{})); !errors.Is(parkErr, unix.EBADF) {
		t.Fatalf("handover with a read-only wake descriptor = %v", parkErr)
	}
}

func TestFullWakePipeAlreadyHasAnInterrupt(t *testing.T) {
	input, source, err := os.Pipe()
	testcheck.NoError(t, err)
	defer func() { _ = input.Close(); _ = source.Close() }()
	w, err := newInputReader(int(input.Fd()))
	testcheck.NoError(t, err)
	defer w.close()
	_, err = source.WriteString("x")
	testcheck.NoError(t, err)
	for {
		_, err = unix.Write(w.out, []byte{0})
		if errors.Is(err, unix.EAGAIN) {
			break
		}
		if !errors.Is(err, unix.EINTR) {
			testcheck.NoError(t, err)
		}
	}
	testcheck.NoError(t, w.wake())
	if ready, err := w.wait(); ready || err != nil {
		t.Fatalf("pending wake = %v, %v", ready, err)
	}
	if ready, err := w.wait(); !ready || err != nil {
		t.Fatalf("input after draining wake = %v, %v", ready, err)
	}
}
