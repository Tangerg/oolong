package program

import (
	"context"
	"errors"
	"io"
	"sync"
)

// ByteBatch is what a [ByteIngress] received since the last delivery. Data belongs to the
// consumer. Final is true once, after every accepted byte, and Err then says how the
// stream ended.
type ByteBatch struct {
	Data  []byte
	Err   error
	Final bool
}

// ByteIngress carries an ordered stream of bytes to the UI goroutine. Write blocks while
// too many bytes wait, so that a fast producer cannot fill the task queue, and writes that
// wait together arrive as one batch.
//
// Its producer must close it. If the program ends first, blocked writes fail with
// [ErrStopped] and the consumer is not called again. A ByteIngress must not be copied after
// construction.
type ByteIngress struct {
	slot      *reservation
	ownerDone <-chan struct{}
	limit     int
	consume   func(ByteBatch)

	mu         sync.Mutex
	batch      ByteBatch
	room, done chan struct{}
}

// ByteIngressConfig requires a dispatcher, a consumer and a positive Limit, which is the
// most bytes that may wait.
type ByteIngressConfig struct {
	Dispatcher Dispatcher
	Limit      int
	Consume    func(ByteBatch)
}

// NewByteIngress fails for a zero or stopped dispatcher.
func NewByteIngress(config ByteIngressConfig) (*ByteIngress, error) {
	if err := validateByteSink(config.Limit, config.Consume); err != nil {
		return nil, err
	}
	queue := config.Dispatcher.tasks
	if queue == nil {
		return nil, ErrStopped
	}

	slot, err := queue.reserve()
	if err != nil {
		return nil, err
	}
	return newByteIngress(slot, config.Limit, config.Consume, queue.done), nil
}

func validateByteSink(limit int, consume func(ByteBatch)) error {
	if limit <= 0 {
		return errors.New("program: byte ingress limit must be positive")
	}
	if consume == nil {
		return errors.New("program: byte ingress requires a consumer")
	}
	return nil
}

func newByteIngress(slot *reservation, limit int, consume func(ByteBatch), ownerDone <-chan struct{}) *ByteIngress {
	i := &ByteIngress{
		slot:      slot,
		ownerDone: ownerDone,
		limit:     limit,
		consume:   consume,
		done:      make(chan struct{}),
	}
	go i.waitForOwner()
	return i
}

// Write copies p. It blocks while Limit bytes wait. A partial count comes with an error.
func (i *ByteIngress) Write(p []byte) (int, error) { return i.write(p, nil) }

func (i *ByteIngress) write(p []byte, cancel <-chan struct{}) (n int, err error) {
	for len(p) > 0 {
		i.mu.Lock()
		if err := i.admitDrainLocked(cancel); err != nil {
			i.mu.Unlock()
			return n, err
		}
		available := i.limit - len(i.batch.Data)
		if available == 0 {
			if i.room == nil {
				i.room = make(chan struct{})
			}
			room := i.room
			i.mu.Unlock()
			select {
			case <-room:
			case <-cancel:
			}
			continue
		}

		take := min(available, len(p))
		i.appendBytesLocked(p[:take])
		i.mu.Unlock()

		n += take
		p = p[take:]
	}
	return n, nil
}

// The consumer keeps each drained slice, so every burst starts without capacity.
// Doubling up to the limit bounds the copies, and a short write on its own allocates only
// its bytes.
func (i *ByteIngress) appendBytesLocked(chunk []byte) {
	if needed := len(i.batch.Data) + len(chunk); needed > cap(i.batch.Data) {
		old := i.batch.Data
		i.batch.Data = make([]byte, len(old), min(i.limit, max(needed, 2*cap(old))))
		copy(i.batch.Data, old)
	}
	i.batch.Data = append(i.batch.Data, chunk...)
}

// Close ends the stream after all accepted bytes.
func (i *ByteIngress) Close() error { return i.CloseWithError(nil) }

// CloseWithError ends the stream with err after all accepted bytes. The first close wins.
// A bare [io.EOF] is a successful end.
func (i *ByteIngress) CloseWithError(err error) error {
	return i.close(streamResult(err))
}

func streamResult(err error) error {
	if err == io.EOF { //nolint:errorlint // Only bare EOF ends a reader successfully.
		return nil
	}
	return err
}

func (i *ByteIngress) close(cause error) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := i.admitDrainLocked(nil); err != nil {
		return err
	}
	i.batch.Final = true
	i.batch.Err = cause
	i.wakeWritersLocked()
	return nil
}

// Done closes after the final batch was consumed or the program ended.
func (i *ByteIngress) Done() <-chan struct{} { return i.done }

// Canceling a write leaves the pending batch alone, which already has its delivery.
func (i *ByteIngress) admitDrainLocked(cancel <-chan struct{}) error {
	if i.batch.Final {
		return io.ErrClosedPipe
	}
	if i.slot == nil {
		return ErrStopped
	}
	select {
	case <-cancel:
		select {
		case <-i.ownerDone:
			return ErrStopped
		default:
			return context.Canceled
		}
	default:
	}
	if len(i.batch.Data) > 0 {
		select {
		case <-i.slot.queue.done:
			return ErrStopped
		default:
			return nil
		}
	}
	if !i.slot.post(i.drain) {
		return ErrStopped
	}
	return nil
}

func (i *ByteIngress) drain() bool {
	i.mu.Lock()
	if i.slot == nil {
		i.mu.Unlock()
		return false
	}
	batch, consume := i.batch, i.consume
	if batch.Final {
		slot := i.detachLocked()
		defer i.settle(slot)
	} else {
		i.batch.Data = nil
		i.wakeWritersLocked()
	}
	i.mu.Unlock()
	consume(batch)
	return true
}

func (i *ByteIngress) waitForOwner() {
	select {
	case <-i.ownerDone:
		i.stop()
	case <-i.done:
	}
}

func (i *ByteIngress) stop() {
	i.mu.Lock()
	slot := i.detachLocked()
	i.mu.Unlock()
	if slot != nil {
		i.settle(slot)
	}
}

// Taking the reservation under mu decides between the final callback and revocation.
func (i *ByteIngress) detachLocked() *reservation {
	slot := i.slot
	i.slot = nil
	i.consume = nil
	i.batch.Data = nil
	i.batch.Err = nil
	i.wakeWritersLocked()
	return slot
}

func (i *ByteIngress) settle(slot *reservation) {
	slot.close()
	close(i.done)
}

// No further turn of the UI goroutine may come to wake them.
func (i *ByteIngress) wakeWritersLocked() {
	if i.room != nil {
		close(i.room)
		i.room = nil
	}
}
