//go:build unix

package main

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"syscall"
	"time"

	"github.com/Tangerg/oolong/ui/core/process"
)

// The command is killed at once on cancellation; the delay only bounds how long
// descendants that inherited its output may keep the pipes open.
const commandOutputDrainTimeout = time.Second

func runProcess(ctx context.Context, argv []string, output io.Writer) error {
	//nolint:noctx,gosec // RunGroup owns cancellation. The caller supplies the command and its literal arguments.
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdout, cmd.Stderr = output, output
	cmd.WaitDelay = commandOutputDrainTimeout
	return process.RunGroup(ctx, cmd, 0)
}

func invalidExecutable(err error) bool { return errors.Is(err, syscall.ENOEXEC) }
