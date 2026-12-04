package main

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// Both child streams share one copier, joined before runProcess returns.
// Preserve a write failure even when the process also exits unsuccessfully.
type commandOutput struct {
	destination io.Writer
	err         error
}

func (c *commandOutput) Write(data []byte) (int, error) {
	if c.err != nil {
		return 0, c.err
	}
	n, err := c.destination.Write(data)
	switch {
	case n < 0 || n > len(data):
		err = errors.Join(fmt.Errorf("run: output returned %d bytes for a %d-byte write", n, len(data)), err)
		n = 0
	case n < len(data) && err == nil:
		err = io.ErrShortWrite
	}
	c.err = err
	return n, err
}

func runCommand(ctx context.Context, arguments []string, output io.Writer) error {
	if err := context.Cause(ctx); err != nil {
		return err
	}
	if len(arguments) == 0 || arguments[0] == "" {
		return errors.New("run: command is empty")
	}
	if output == nil {
		output = io.Discard
	}
	captured := &commandOutput{destination: output}
	err := runProcess(ctx, arguments, captured)
	if captured.err != nil && !errors.Is(err, captured.err) {
		err = errors.Join(captured.err, err)
	}
	if cause := context.Cause(ctx); cause != nil && !errors.Is(err, cause) {
		return errors.Join(cause, err)
	}
	return err
}
