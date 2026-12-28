package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImageRejectsUnreadableAndOversizedInputsBeforeStarting(t *testing.T) {
	directory := t.TempDir()
	if err := run(t.Context(), directory, nil); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("directory admitted: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	path := filepath.Join(directory, "image.png")
	if err := run(ctx, path, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request reached file admission: %v", err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("os.WriteFile: %v", err)
	}
	if err := os.Truncate(path, maxPNGFileBytes+1); err != nil {
		t.Fatalf("os.Truncate: %v", err)
	}
	if err := run(t.Context(), path, nil); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized file admitted: %v", err)
	}
}
