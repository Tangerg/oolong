//go:build windows

package main

import (
	"context"
	"os/exec"
	"syscall"
)

const defaultEditor = "notepad.exe"

const editorFileEnvironment = "OOLONG_EDITOR_FILE"

func editorCommand(ctx context.Context, editor, filename string) (*exec.Cmd, error) {
	const interpreter = "cmd.exe"
	cmd := exec.CommandContext(ctx, interpreter)
	// cmd.exe does not unquote like Go. /S removes only the outer quotes. /D and /V:OFF
	// keep startup commands and delayed expansion from changing the file name.
	cmd.Args = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: interpreter + ` /D /V:OFF /S /C "` + editor + ` "%` + editorFileEnvironment + `%""`,
	}
	cmd.Env = append(cmd.Environ(), editorFileEnvironment+"="+filename)
	return cmd, nil
}
