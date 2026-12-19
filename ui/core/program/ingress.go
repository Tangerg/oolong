package program

import (
	"context"
	"errors"
	"io"
	"sync"
)

// ByteBatch is one owner-side delivery from a [ByteIngress].
//
// Data is the ordered concatenation of bytes accepted since the previous delivery.
// The consumer owns it and may retain or change it after the callback returns. Final
// is true exactly once, after every accepted byte; Err is meaningful only then. A nil
// Err is successful completion.
type ByteBatch struct {
	Data  []byte
	Err   error
	Final bool
}

// ByteIngress carries a lossless ordered byte stream to an interface owner.
//
// Write may block when limit bytes are waiting for the owner, applying backpressure
// at the producer rather than growing [Dispatcher]'s general task queue. Adjacent
// writes are combined and at most one delivery task is pending at a time. The
// consumer is always called on the interface goroutine.
//
// Close or CloseWithError completes the stream after all accepted bytes. When the
// program stops first, blocked writes return [ErrStopped], pending bytes are released,
// and the consumer is not called from a background goroutine. A ByteIngress must be
// closed by its producer; its internal cancellation waiter then exits. A ByteIngress
// must not be copied after construction: its pending bytes,
// backpressure and final delivery belong to one stream.
type ByteIngress struct {
	slot      *reservation
	ownerDone <-chan struct{}
	limit     int
	consume   func(ByteBatch)

	mu         sync.Mutex
	batch      ByteBatch
	room, done chan struct{}
}

// ByteIngressConfig owns the complete construction contract of a [ByteIngress].
// Dispatcher and Consume are required. Limit is the maximum number of bytes accepted
// but not yet taken by the interface owner and must be positive.
type ByteIngressConfig struct {
	Dispatcher Dispatcher
	Limit      int
	Consume    func(ByteBatch)
}

// NewByteIngress refuses a stopped or zero dispatcher because it has no owner
// on which to invoke config.Consume.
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

// Write accepts p in order, blocking while limit bytes are pending. It copies p; the
// caller may reuse p after Write returns. A partial count is accompanied by an error.
func (i *ByteIngress) Write(p []byte) (int, error) { return i.write(p, nil) }

func (i *ByteIngress) write(p []byte, cancel <-chan struct{}) (n int, err error) {
	for len(p) > 0 {
		i.mu.Lock()
		if err := i.admitDrain(cancel); err != nil {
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
		i.appendBytes(p[:take])
		i.mu.Unlock()

		n += take
		p = p[take:]
	}
	return n, nil
}

// The consumer owns each drained slice, so a burst starts from zero capacity
// every time. Double up to the byte limit to bound growth copies. A lone
// short write allocates only its own bytes.
func (i *ByteIngress) appendBytes(chunk []byte) {
	if needed := len(i.batch.Data) + len(chunk); needed > cap(i.batch.Data) {
		old := i.batch.Data
		i.batch.Data = make([]byte, len(old), min(i.limit, max(needed, 2*cap(old))))
		copy(i.batch.Data, old)
	}
	i.batch.Data = append(i.batch.Data, chunk...)
}

// Close completes the stream successfully after all accepted bytes are delivered.
func (i *ByteIngress) Close() error { return i.CloseWithError(nil) }

// CloseWithError completes the stream with err after all accepted bytes are
// delivered. The first close wins. Bare [io.EOF] is normalized to successful
// completion; wrapped or joined errors are preserved as failures.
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
	if err := i.admitDrain(nil); err != nil {
		return err
	}
	i.batch.Final = true
	i.batch.Err = cause
	i.wakeWriters()
	return nil
}

// Done closes after the final batch is consumed or the interface owner stops.
func (i *ByteIngress) Done() <-chan struct{} { return i.done }

// The pending batch already has a queued or claimed drain. A producer's
// cancellation interrupts Write but leaves that batch and its final drain live.
func (i *ByteIngress) admitDrain(cancel <-chan struct{}) error {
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
		slot := i.detach()
		defer i.settle(slot)
	} else {
		i.batch.Data = nil
		i.wakeWriters()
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
	slot := i.detach()
	i.mu.Unlock()
	if slot != nil {
		i.settle(slot)
	}
}

// Taking the reservation under mu assigns settlement to either the final
// callback or revocation. Final remains observable by subsequent writers.
func (i *ByteIngress) detach() *reservation {
	slot := i.slot
	i.slot = nil
	i.consume = nil
	i.batch.Data = nil
	i.batch.Err = nil
	i.wakeWriters()
	return slot
}

func (i *ByteIngress) settle(slot *reservation) {
	slot.close()
	close(i.done)
}

// Closing admission must wake every blocked writer even without another owner turn.
func (i *ByteIngress) wakeWriters() {
	if i.room != nil {
		close(i.room)
		i.room = nil
	}
}
