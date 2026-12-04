//go:build !unix && !windows

package main

import (
	"context"
	"errors"
	"os/exec"
)

const defaultEditor = "vi"

func editorCommand(context.Context, string, string) (*exec.Cmd, error) {
	return nil, errors.ErrUnsupported
}
