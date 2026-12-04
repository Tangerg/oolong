package regularfile

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestFileAndPrefixApplyTheirByteLimits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes")
	if err := os.WriteFile(path, []byte("four"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int64{0, 2, 4, 8} {
		prefix, err := ReadPrefix(t.Context(), path, limit)
		if err != nil || string(prefix) != "four"[:min(limit, 4)] {
			t.Errorf("prefix at %d = %q, %v", limit, prefix, err)
		}
		whole, err := ReadFile(t.Context(), path, limit)
		if limit < 4 && (err == nil || whole != nil) || limit >= 4 && (err != nil || string(whole) != "four") {
			t.Errorf("whole file at %d = %q, %v", limit, whole, err)
		}
	}
}

func TestFileReadChecksCancellationBetweenReads(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	source := bytes.NewReader([]byte("firstsecond"))
	reader := contextReader{context: ctx, reader: source}
	buffer := make([]byte, len("first"))
	if n, err := reader.Read(buffer); err != nil || string(buffer[:n]) != "first" {
		t.Fatalf("first read = %q, %v", buffer[:n], err)
	}
	cancel()
	if n, err := reader.Read(buffer); n != 0 || !errors.Is(err, context.Canceled) || source.Len() != len("second") {
		t.Fatalf("read after cancellation = %d, %v; source has %d bytes left", n, err, source.Len())
	}
}

func TestFileAndReaderPreserveCancellationCause(t *testing.T) {
	cause := errors.New("image request ended")
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(cause)
	path := filepath.Join(t.TempDir(), "absent")
	for _, read := range []func(context.Context, string, int64) ([]byte, error){ReadFile, ReadPrefix} {
		if _, err := read(ctx, path, 8); err != cause { //nolint:errorlint // Task classification requires the bare cause.
			t.Errorf("cancelled admission = %v", err)
		}
	}
	source := bytes.NewReader([]byte("unread"))
	reader := contextReader{context: ctx, reader: source}
	if n, err := reader.Read(make([]byte, 8)); n != 0 || !errors.Is(err, cause) || source.Len() != len("unread") {
		t.Fatalf("cancelled file read = %d, %v; remaining=%d", n, err, source.Len())
	}
}

type fileReadFunc func([]byte) (int, error)

func (f fileReadFunc) Read(p []byte) (int, error) { return f(p) }

func TestFileReadPreservesAnIndependentFailureDuringCancellation(t *testing.T) {
	cause := errors.New("image request ended")
	readFailure := errors.New("filesystem read failed")
	for _, test := range []struct {
		readErr     error
		independent bool
	}{
		{readErr: nil},
		{readErr: io.EOF},
		{readErr: readFailure, independent: true},
		{readErr: errors.Join(io.EOF, readFailure), independent: true},
	} {
		ctx, cancel := context.WithCancelCause(t.Context())
		reader := contextReader{context: ctx, reader: fileReadFunc(func(p []byte) (int, error) {
			cancel(cause)
			return copy(p, "part"), test.readErr
		})}
		buffer := make([]byte, 8)
		n, err := reader.Read(buffer)
		if n != len("part") || !errors.Is(err, cause) {
			t.Errorf("read result %v lost cancellation: %d, %v", test.readErr, n, err)
		}
		if test.independent && !errors.Is(err, test.readErr) {
			t.Errorf("read result %v was hidden by cancellation: %v", test.readErr, err)
		}
		if !test.independent && err != cause { //nolint:errorlint // Task outcomes distinguish bare cancellation from wrapped diagnostics.
			t.Errorf("pure cancellation was wrapped as another failure: %v", err)
		}
	}
}
