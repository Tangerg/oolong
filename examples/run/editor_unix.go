//go:build unix

package main

import (
	"context"
	"os/exec"
)

const defaultEditor = "vi"

func editorCommand(ctx context.Context, editor, filename string) (*exec.Cmd, error) {
	// EDITOR can use shell syntax. The file name is an argument, so the shell does not
	// parse it.
	//nolint:gosec // The user chooses the command.
	return exec.CommandContext(ctx, "sh", "-c", editor+` "$@"`, "oolong-editor", filename), nil
}
