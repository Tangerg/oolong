//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/kit"
)

func TestPreviewRejectsFIFOWithoutWaitingForAWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("syscall.Mkfifo: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := readPreview(t.Context(), path, kit.Theme{})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("preview blocked on FIFO")
	}
}

func TestPreviewLimitsASingleLongLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large")
	if err := os.WriteFile(path, []byte(strings.Repeat("a", 1<<20)), 0o600); err != nil {
		t.Fatalf("os.WriteFile: %v", err)
	}
	lines, err := readPreview(t.Context(), path, kit.Theme{})
	if err != nil {
		t.Fatalf("readPreview: %v", err)
	}
	if len(lines) != 1 || len(lines[0].String()) != 64<<10 {
		t.Fatal("preview exceeded byte budget")
	}
}
