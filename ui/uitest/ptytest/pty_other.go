//go:build !darwin && !linux

package ptytest

import (
	"os"
	"os/exec"
)

// The assertions in this package are byte-stream arithmetic and work anywhere. It
// is the PTY operations that require platform support.

const supported = false

func Open() (primary, replica *os.File, err error) { return nil, nil, ErrUnsupported }

func attach(*exec.Cmd, *os.File) {}

func setSize(*os.File, uint16, uint16) error { return ErrUnsupported }

func readClosed(error) bool { return false }
