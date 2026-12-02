//go:build unix

package mermaid

import (
	"context"
	"errors"
	"os/exec"
	"time"

	"github.com/Tangerg/oolong/ui/core/process"
)

const gracefulExitTimeout = time.Second

func platformSupported() error {
	if !process.Supported() {
		return errors.ErrUnsupported
	}
	return nil
}

// run reports what happened to the process group; the caller owns ctx and
// therefore reports its cause.
func run(ctx context.Context, backend launch) error {
	cmd := exec.Command(backend.path, backend.args...) //nolint:noctx,gosec // RunGroup owns cancellation and joins it before reaping; the backend is trusted configuration.
	cmd.Dir = backend.dir
	cmd.Stdin = backend.stdin
	cmd.Stdout, cmd.Stderr = backend.output, backend.output
	cmd.WaitDelay = gracefulExitTimeout
	return process.RunGroup(ctx, cmd, gracefulExitTimeout)
}
