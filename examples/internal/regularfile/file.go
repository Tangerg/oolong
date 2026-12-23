// Package regularfile reads files for a preview. It follows no symbolic links and does not
// block on a pipe.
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

// ReadFile fails for a file of more than maxBytes.
func ReadFile(ctx context.Context, path string, maxBytes int64) ([]byte, error) {
	return read(ctx, path, maxBytes, true)
}

// ReadPrefix reads at most maxBytes.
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
	// Join only a failed close, so that a bare context.Canceled is still recognized.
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
	// Not every platform can open a file without following a link, so check that it is the
	// selected one.
	if selected != nil && !os.SameFile(selected, info) {
		return nil, errors.New("selected file changed while opening")
	}
	limit := maxBytes
	tooLarge := func() error { return fmt.Errorf("file exceeds %d bytes", maxBytes) }
	if whole {
		if info.Size() > maxBytes {
			return nil, tooLarge()
		}
		// One byte more shows that the file has grown since Stat.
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

// contextReader checks ctx between reads. It cannot interrupt a read that blocks in the
// kernel.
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
	// Only a bare io.EOF is the end. A wrapped one can hold another failure.
	if err == nil || err == io.EOF {
		return n, cause
	}
	return n, errors.Join(err, cause)
}
