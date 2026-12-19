package program

import (
	"context"
	"errors"
	"io"
)

// StreamWork sends ordered bytes from Produce on a worker to Consume on the UI
// owner. Writes block while Limit bytes are pending. Produce owns the writer for
// the duration of the call. Its return value closes the stream. Bare io.EOF
// succeeds. Panics and runtime.Goexit fail with ErrTaskAborted as for Work.
type StreamWork struct {
	Limit   int
	Produce func(context.Context, io.Writer) error
	Consume func(ByteBatch)
}

// A producer can write bytes. Only its returned outcome can end the stream.
type streamWriter struct {
	ingress *ByteIngress
	cancel  <-chan struct{}
}

func (w streamWriter) Write(p []byte) (int, error) { return w.ingress.write(p, w.cancel) }

// StartStream reserves a worker and a bounded byte ingress on this scope's
// session. Refusal starts neither. While the scope is live, every accepted byte
// precedes or accompanies the single final batch. Task.Done observes Produce's
// outcome and Task.Settled observes final delivery or revocation. Task.Cancel
// interrupts pending and future writes with context.Canceled and the count
// accepted so far. Produce still owns its outcome. Closing the scope revokes
// pending batches and unblocks writers with ErrStopped.
func (s *Scope) StartStream(work StreamWork) (*Task, error) {
	if work.Produce == nil {
		return nil, errors.New("program: stream requires Produce")
	}
	if err := validateByteSink(work.Limit, work.Consume); err != nil {
		return nil, err
	}
	worker, err := s.reserve()
	if err != nil {
		return nil, err
	}
	bytes, err := worker.queue.reserve()
	if err != nil {
		worker.close()
		return nil, err
	}
	task, ctx := s.newTask(worker.queue, false)
	consume := work.Consume
	ingress := newByteIngress(bytes, work.Limit, func(batch ByteBatch) {
		if batch.Final {
			task.apply(s, func() { consume(batch) })
		} else if s.eligible() {
			consume(batch)
		}
	}, s.ctx.Done())
	produce := work.Produce
	go task.run(ctx, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, streamResult(produce(ctx, streamWriter{ingress: ingress, cancel: ctx.Done()}))
	}, func(_ struct{}, err error) {
		defer worker.close()
		_ = ingress.close(err)
	})
	return task, nil
}
