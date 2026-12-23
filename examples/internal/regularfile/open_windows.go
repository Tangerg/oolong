package regularfile

import (
	"os"
	"syscall"
)

func open(path string) (*os.File, os.FileInfo, error) {
	// Open a link itself instead of following it.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0) //nolint:gosec // The reader checks the selected handle before reading its contents.
	return file, nil, err
}
