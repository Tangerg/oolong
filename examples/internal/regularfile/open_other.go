//go:build !unix && !windows

package regularfile

import "os"

func open(path string) (*os.File, os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errNotRegular
	}
	file, err := os.Open(path) //nolint:gosec // The reader verifies this handle against info before reading.
	return file, info, err
}
