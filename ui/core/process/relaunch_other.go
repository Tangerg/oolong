//go:build !unix && !windows

package process

import (
	"errors"
	"os/exec"
)

func relaunch(*exec.Cmd) (int, error) { return 0, errors.ErrUnsupported }
