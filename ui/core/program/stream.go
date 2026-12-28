package program

import (
	"context"
	"errors"
	"io"
)

// StreamWork sends what Produce writes on a worker to Consume on the UI goroutine. A write
// blocks while Limit bytes wait. The result of Produce ends the stream, and a bare io.EOF
// is a successful end. A Produce that panics fails with [ErrTaskAborted].
type StreamWork struct {
	Limit   int
	Produce func(context.Context, io.Writer) error
	Consume func(ByteBatch)
}

// streamWriter cannot close the stream; only the result of the producer can.
type streamWriter struct {
	ingress *ByteIngress
	cancel  <-chan struct{}
}

func (w streamWriter) Write(p []byte) (int, error) { return w.ingress.write(p, w.cancel) }

// StartStream starts work, or nothing if it fails. While the scope is open, every accepted
// byte arrives before or with the final batch. [Task.Done] follows Produce, and
// [Task.Settled] the final delivery.
//
// [Task.Cancel] fails pending and later writes with [context.Canceled], and Produce still
// decides the result. Closing the scope drops pending batches and fails writes with
// [ErrStopped].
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
		_ = ingress.close(err) // Only a stream that has already ended refuses to close.
	})
	return task, nil
}
