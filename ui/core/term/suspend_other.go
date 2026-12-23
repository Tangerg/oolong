//go:build !unix

package term

import (
	"errors"
	"fmt"
)

// Suspend returns [errors.ErrUnsupported]: this platform has no job control.
func Suspend() error {
	return fmt.Errorf("term: suspend: %w", errors.ErrUnsupported)
}
