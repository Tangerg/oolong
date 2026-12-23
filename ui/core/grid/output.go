package grid

import (
	"bytes"
	"io"
)

// writeAll uses [io.Copy], which rejects a short write that reports no error.
func writeAll(w io.Writer, data []byte) error {
	_, err := io.Copy(w, bytes.NewReader(data))
	return err
}
