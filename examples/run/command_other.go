//go:build !unix && !windows

package main

import (
	"context"
	"errors"
	"io"
)

func runProcess(context.Context, []string, io.Writer) error { return errors.ErrUnsupported }

func invalidExecutable(error) bool { return false }
