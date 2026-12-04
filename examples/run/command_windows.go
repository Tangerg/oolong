//go:build windows

package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"

	"golang.org/x/sys/windows"

	"github.com/Tangerg/oolong/ui/core/process"
)

func runProcess(ctx context.Context, argv []string, destination io.Writer) (err error) {
	input, err := os.Open(os.DevNull)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, input.Close()) }()
	output, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() { _ = output.Close(); _ = writer.Close() }()
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	job, err := process.NewJob()
	if err != nil {
		return err
	}
	child, err := job.Start(process.JobStartConfig{
		Path: argv[0], Args: argv,
		Stdin: input, Stdout: writer, Stderr: writer,
	})
	if err != nil {
		return errors.Join(err, job.Close())
	}
	if err := writer.Close(); err != nil {
		closeErr := job.Close()
		_, waitErr := child.Wait()
		return errors.Join(err, closeErr, waitErr)
	}
	copied := make(chan error, 1)
	go func() {
		_, err := io.Copy(destination, output)
		copied <- err
	}()
	return waitCommand(ctx, child, job, output, copied)
}

func waitCommand(ctx context.Context, child *os.Process, job *process.Job, output *os.File, copied <-chan error) error {
	finished := make(chan struct{})
	stopped := make(chan error, 1)
	go func() {
		select {
		case <-ctx.Done():
		case <-finished:
		}
		// Closing the job terminates surviving descendants and waits for them.
		stopped <- job.Close()
	}()
	state, waitErr := child.Wait()
	close(finished)
	stopErr := <-stopped
	if stopErr != nil {
		stopErr = errors.Join(stopErr, output.Close())
	}
	copyErr := <-copied
	if waitErr == nil && !state.Success() {
		waitErr = &exec.ExitError{ProcessState: state}
	}
	return errors.Join(waitErr, stopErr, copyErr)
}

func invalidExecutable(err error) bool {
	return errors.Is(err, windows.ERROR_BAD_EXE_FORMAT) || errors.Is(err, windows.ERROR_EXE_MACHINE_TYPE_MISMATCH)
}
