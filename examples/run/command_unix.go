//go:build unix

package main

import (
	"context"
	"time"

	"github.com/Tangerg/oolong/ui/core/process"
)

// The command is killed at once on cancellation; the delay only bounds how long
// descendants that inherited its output may keep the pipes open.
const commandOutputDrainTimeout = time.Second

func (c *commandProcess) run(ctx context.Context) error {
	c.cmd.WaitDelay = commandOutputDrainTimeout
	return process.RunGroup(ctx, c.cmd, 0)
}
