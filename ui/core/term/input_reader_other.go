//go:build !unix && !windows

package term

import (
	"errors"
	"os"
	"time"
)

// inputReader refuses to read: without a way to interrupt a read, shutdown could not
// wait for the reader.
type inputReader struct{}

func newInputReader(int) (*inputReader, error) { return &inputReader{}, nil }

func (r *inputReader) interruptible() bool { return false }

func (r *inputReader) read(*os.File, *writeHistory) readResult {
	return readResult{at: time.Now(), err: errors.ErrUnsupported}
}

func (r *inputReader) reset() {}

func (r *inputReader) buffered() bool { return false }

func (r *inputReader) wake() error { return nil }

func (r *inputReader) stop() error { return nil }

func (r *inputReader) close() {}
