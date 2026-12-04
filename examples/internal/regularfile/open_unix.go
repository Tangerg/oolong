//go:build unix

package regularfile

import (
	"os"
	"syscall"
)

func open(path string) (*os.File, os.FileInfo, error) {
	// The selected path is intentionally user-controlled; only regular files are read.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0) // #nosec G304 -- local file browser selection
	return file, nil, err
}
