// Package regularfile prevents local previews from following a selected link or
// waiting for a pipe writer before the regular-file boundary can reject it.
package regularfile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

var errNotRegular = errors.New("selected path requires a regular file")

// ReadFile requires the complete file to fit within maxBytes.
func ReadFile(ctx context.Context, path string, maxBytes int64) ([]byte, error) {
	return read(ctx, path, maxBytes, true)
}

// ReadPrefix returns at most maxBytes from the selected file.
func ReadPrefix(ctx context.Context, path string, maxBytes int64) ([]byte, error) {
	return read(ctx, path, maxBytes, false)
}

func read(ctx context.Context, path string, maxBytes int64, whole bool) (data []byte, err error) {
	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	if maxBytes < 0 {
		return nil, errors.New("regularfile: negative byte limit")
	}
	file, selected, err := open(path)
	if err != nil {
		return nil, err
	}
	// A successful close preserves a bare cancellation for task classification.
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNotRegular
	}
	// Platforms without no-follow opens must match the handle to the selected entry.
	if selected != nil && !os.SameFile(selected, info) {
		return nil, errors.New("selected file changed while opening")
	}
	limit := maxBytes
	tooLarge := func() error { return fmt.Errorf("file exceeds %d bytes", maxBytes) }
	if whole {
		if info.Size() > maxBytes {
			return nil, tooLarge()
		}
		// Reading one extra byte detects growth after Stat.
		limit = min(maxBytes, math.MaxInt64-1) + 1
	}
	data, err = io.ReadAll(contextReader{ctx, io.LimitReader(file, limit)})
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, tooLarge()
	}
	return data, nil
}

// Cancellation is checked around regular-file reads. It cannot interrupt a
// filesystem that blocks inside its own kernel read or open operation.
type contextReader struct {
	context context.Context //nolint:containedctx // The adapter lives within one file read; io.Reader cannot accept that call's context.
	reader  io.Reader
}

func (r contextReader) Read(data []byte) (int, error) {
	if err := context.Cause(r.context); err != nil {
		return 0, err
	}
	n, err := r.reader.Read(data)
	cause := context.Cause(r.context)
	if cause == nil || errors.Is(err, cause) {
		return n, err
	}
	// A wrapped EOF may carry an independent failure that cancellation cannot erase.
	if err == nil || err == io.EOF {
		return n, cause
	}
	return n, errors.Join(err, cause)
}
