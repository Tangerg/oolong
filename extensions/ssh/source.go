package ssh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/core/deadline"
	"github.com/Tangerg/oolong/ui/core/input"
)

const (
	inputChunkBytes          = 4096
	queuedReadResults        = 4
	maxConsecutiveEmptyReads = 100
)

type readResult struct {
	data []byte
	at   time.Time
	err  error
}

var errReadInterrupted = errors.New("ssh: input read interrupted; reader ended")

type eventSource struct {
	in io.Reader

	windows *windowFeed
	clip    *clipboard.Channel

	events chan input.Event
	raw    chan readResult
	stop   <-chan struct{}
	cancel context.CancelFunc
	done   chan struct{}

	err error
}

func newEventSource(
	parent context.Context,
	in io.Reader,
	windows *windowFeed,
	clip *clipboard.Channel,
) *eventSource {
	ctx, cancel := context.WithCancel(parent)
	s := &eventSource{
		in:      in,
		windows: windows,
		clip:    clip,
		events:  make(chan input.Event),
		raw:     make(chan readResult, queuedReadResults),
		stop:    ctx.Done(),
		cancel:  cancel,
		done:    make(chan struct{}),
	}
	go s.readInput()
	go s.run()
	return s
}

func (s *eventSource) Events() <-chan input.Event { return s.events }

// Err is set before Events closes.
func (s *eventSource) Err() error { return s.err }

// close does not wait for the reader. A read of the channel has no deadline and ends only
// with the channel.
func (s *eventSource) close() {
	s.cancel()
	<-s.done
}

// readInput does not start another read after close, because later bytes belong to the
// caller.
func (s *eventSource) readInput() {
	final := readResult{err: errReadInterrupted}
	// This is a defer of its own, because formatting the value of a panic can panic again.
	defer func() {
		if final.err == nil {
			return
		}
		if final.at.IsZero() {
			final.at = time.Now()
		}
		s.offer(final)
	}()
	defer func() {
		if v := recover(); v != nil {
			cause, ok := v.(error)
			if !ok {
				cause = fmt.Errorf("panic: %v", v)
			}
			final.err = errors.Join(errReadInterrupted, cause)
		}
	}()

	final = s.readChunks()
}

func (s *eventSource) readChunks() readResult {
	buffer := make([]byte, inputChunkBytes)
	emptyReads := 0
	for !s.ending() {
		n, err := s.in.Read(buffer)
		at := time.Now()
		if n < 0 || n > len(buffer) {
			err = errors.Join(fmt.Errorf("ssh: reader returned invalid byte count %d", n), err)
			n = 0
		}
		if n > 0 {
			emptyReads = 0
		} else if err == nil {
			emptyReads++
			if emptyReads >= maxConsecutiveEmptyReads {
				err = io.ErrNoProgress
			}
		}
		if n == 0 && err == nil {
			continue
		}
		result := readResult{data: append([]byte(nil), buffer[:n]...), at: at, err: err}
		if err != nil {
			return result
		}
		if !s.offer(result) {
			break
		}
	}
	return readResult{}
}

// offer checks for the end first, because select picks at random if both are ready.
func (s *eventSource) offer(result readResult) bool {
	if s.ending() {
		return false
	}
	select {
	case s.raw <- result:
		return true
	case <-s.stop:
		return false
	}
}

func (s *eventSource) ending() bool {
	select {
	case <-s.stop:
		return true
	default:
		return false
	}
}

func (s *eventSource) run() {
	defer close(s.done)
	defer close(s.events)
	defer s.cancel()
	var resized <-chan input.Resize
	if s.windows != nil {
		resized = s.windows.events
	}
	stream := input.NewStream(input.StreamConfig{Clipboard: s.clip})

	due := deadline.NewTimer()
	defer due.Stop()

	for {
		due.Schedule(stream.DueAt())
		select {
		case result := <-s.raw:
			if !s.take(stream, result) {
				return
			}
		case <-due.Channel():
			if !s.drainRaw(stream) || !s.deliver(stream.Expire(time.Now())) {
				return
			}
		case size, ok := <-resized:
			if !ok {
				s.err = s.windows.result()
				return
			}
			if !s.deliver([]input.Event{size}) {
				return
			}
		case <-s.stop:
			return
		}
	}
}

func (s *eventSource) take(stream *input.Stream, result readResult) bool {
	if s.deliver(stream.Feed(result.data, result.at)) {
		if result.err == nil {
			return true
		}
		s.deliver(stream.Flush(result.at))
	}
	if result.err != io.EOF { //nolint:errorlint // Only bare EOF ends a reader successfully; wrapped or joined failures must survive.
		s.err = result.err
	}
	return false
}

func (s *eventSource) drainRaw(stream *input.Stream) bool {
	for {
		select {
		case result := <-s.raw:
			if !s.take(stream, result) {
				return false
			}
		default:
			return true
		}
	}
}

func (s *eventSource) deliver(events []input.Event) bool {
	for _, event := range events {
		select {
		case s.events <- event:
		case <-s.stop:
			return false
		}
	}
	return true
}
