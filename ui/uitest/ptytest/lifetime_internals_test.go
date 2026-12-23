package ptytest

import (
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// Only a file in the runtime's poller accepts a deadline, and only for such a file does
// Close end a waiting read.
func TestThePrimaryCanBeUnblocked(t *testing.T) {
	if !Supported() {
		t.Skip("no pty on this platform")
	}
	primary, replica, err := Open()
	testcheck.NoError(t, err)
	defer func() {
		_ = replica.Close()
		_ = primary.Close()
	}()
	if err := primary.SetReadDeadline(time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("the pty primary cannot be unblocked: %v", err)
	}
	testcheck.NoError(t, primary.SetReadDeadline(time.Time{}))
}

// SetSize must not use Fd, which puts the file back into blocking mode.
func TestSizingKeepsThePrimaryUnblockable(t *testing.T) {
	if !Supported() {
		t.Skip("no pty on this platform")
	}
	primary, replica, err := Open()
	testcheck.NoError(t, err)
	defer func() {
		_ = replica.Close()
		_ = primary.Close()
	}()
	testcheck.NoError(t, SetSize(primary, Size{Cols: 80, Rows: 24}))
	if err := primary.SetReadDeadline(time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("sizing the pty made its primary unblockable: %v", err)
	}
}
