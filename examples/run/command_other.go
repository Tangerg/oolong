//go:build !unix && !windows

package main

import (
	"context"
	"errors"
	"io"
)

func runProcess(ctx context.Context, _ []string, _ io.Writer) error {
	if err := context.Cause(ctx); err != nil {
		return err
	}
	return errors.ErrUnsupported
}

func invalidExecutable(error) bool { return false }
