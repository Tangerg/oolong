package main

import (
	"context"
	"errors"

	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/text"
)

// outputPump reads the output on a worker. feed, flush and offer run on the UI goroutine.
type outputPump struct {
	command  []string
	owner    program.Dispatcher
	progress <-chan struct{}
	feed     func(chunk string) ([]text.Line, error)
	flush    func() ([]text.Line, error)
	offer    func(lines []text.Line) (rest []text.Line, err error)
}

// Stopping the process must not drop output that was already decoded, so deliver uses ctx
// and not processContext.
func (p *outputPump) run(ctx context.Context) error {
	processContext, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	output := &commandWriter{write: func(data []byte) error {
		err := p.deliver(ctx, func() ([]text.Line, error) {
			lines, decodeErr := p.feed(string(data))
			if decodeErr != nil {
				cancel(decodeErr)
			}
			return lines, decodeErr
		})
		if err != nil {
			cancel(err)
		}
		return err
	}}
	result := runCommand(processContext, p.command, output)
	if processContext.Err() != nil {
		return result
	}
	return errors.Join(result, p.deliver(ctx, p.flush))
}

// deliver waits while the scrollback has no room. Lines that were taken are never offered
// again.
func (p *outputPump) deliver(ctx context.Context, decode func() ([]text.Line, error)) error {
	var lines []text.Line
	var decodeErr error
	for {
		err := p.owner.Invoke(ctx, func() error {
			if decode != nil {
				lines, decodeErr = decode()
				decode = nil
			}
			var err error
			lines, err = p.offer(lines)
			if err == publication.ErrCapacity { //nolint:errorlint // Only direct backpressure keeps this prefix eligible for retry.
				return nil
			}
			return err
		})
		if err != nil || len(lines) == 0 {
			return errors.Join(decodeErr, err)
		}
		select {
		case <-p.progress:
		case <-ctx.Done():
			return errors.Join(decodeErr, context.Cause(ctx))
		}
	}
}

type commandWriter struct{ write func([]byte) error }

func (w *commandWriter) Write(data []byte) (int, error) {
	if err := w.write(data); err != nil {
		return 0, err
	}
	return len(data), nil
}
