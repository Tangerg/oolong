package term

import (
	"errors"
	"io"
	"time"

	"github.com/Tangerg/oolong/ui/core/deadline"
	"github.com/Tangerg/oolong/ui/core/input"
)

// readChunkBytes is the most text that one readResult holds.
const readChunkBytes = 4096

type readResult struct {
	data    []byte
	at      time.Time
	firstAt *time.Time
	err     error
	restart bool
}

// decode feeds the first byte with its own time, because a console character can begin
// in one read and end in the next.
func (r readResult) decode(stream *input.Stream) []input.Event {
	if r.firstAt == nil {
		return stream.Feed(r.data, r.at)
	}
	events := stream.Feed(r.data[:1], *r.firstAt)
	return append(events, stream.Feed(r.data[1:], r.at)...)
}

func (r readResult) failure(deliveryErr error) error {
	if r.err == nil || r.err == io.EOF { //nolint:errorlint // Only bare EOF denotes a clean input end.
		return deliveryErr
	}
	return errors.Join(r.err, deliveryErr)
}

type pump struct {
	raw <-chan readResult
	// end is the last read of the probe, if the input ended there.
	end     *readResult
	resized <-chan input.Resize
	stop    <-chan struct{}

	out chan input.Event
	// deliveryStopped ends delivery while replies are still read, which releasing images
	// needs.
	deliveryStopped <-chan struct{}
	// stream may hold an unfinished sequence or a pending Escape from the probe.
	stream *input.Stream
	// early holds events from before the pump started. Sending them to out right away could
	// fill it before anyone reads.
	early   []input.Event
	consume func(input.Event) (bool, error)
}

// run returns nil for EOF and for stop. The caller stores the result before it closes
// out, so whoever sees out closed can read the result.
func (p *pump) run() error {
	if delivered, err := p.send(p.early); !delivered {
		if p.end != nil {
			return p.end.failure(err)
		}
		return err
	}
	p.early = nil
	if p.end != nil {
		_, err := p.take(*p.end)
		return err
	}

	due := deadline.NewTimer()
	defer due.Stop()
	for {
		due.Schedule(p.stream.DueAt())
		select {
		case result := <-p.raw:
			if done, err := p.take(result); done {
				return err
			}
		case <-due.Channel():
			if done, err := p.drainRaw(); done {
				return err
			}
			if delivered, err := p.send(p.stream.Expire(time.Now())); !delivered {
				return err
			}
		case resized := <-p.resized:
			if delivered, err := p.send([]input.Event{resized}); !delivered {
				return err
			}
		case <-p.stop:
			return nil
		}
	}
}

func (p *pump) take(result readResult) (done bool, err error) {
	if result.restart {
		p.stream.Reset()
		return false, nil
	}
	delivered, deliveryErr := p.send(result.decode(p.stream))
	if delivered && result.err == nil {
		return false, nil
	}
	if delivered {
		_, deliveryErr = p.send(p.stream.Flush(result.at))
	}
	return true, result.failure(deliveryErr)
}

// drainRaw handles the reads that are already queued, which came before the timer.
func (p *pump) drainRaw() (done bool, err error) {
	for {
		select {
		case result := <-p.raw:
			if done, err := p.take(result); done {
				return true, err
			}
		default:
			return false, nil
		}
	}
}

// send returns false if the pump was stopped, and drops the remaining events.
func (p *pump) send(events []input.Event) (bool, error) {
	for _, ev := range events {
		if p.consume != nil {
			consumed, err := p.consume(ev)
			if err != nil {
				return false, err
			}
			if consumed {
				continue
			}
		}
		select {
		case <-p.deliveryStopped:
			continue
		default:
		}
		select {
		case p.out <- ev:
		case <-p.deliveryStopped:
		case <-p.stop:
			return false, nil
		}
	}
	return true, nil
}

// read returns to this loop after every bounded read, so that a handover or shutdown
// can take the input without interrupting the kernel.
func (t *Terminal) read(raw chan<- readResult) {
	defer close(t.readerDone)
	defer t.inputReader.close()
	for {
		// Text already taken from the console came before the handover.
		if !t.inputReader.buffered() {
			t.handed.park(t.stop)
		}
		if t.stopped() {
			return
		}
		if t.restartInput.Swap(false) {
			t.inputReader.reset()
			if !t.sendRead(raw, readResult{restart: true}) {
				return
			}
		}

		result := t.inputReader.read(t.in, &t.writer.completion)
		if len(result.data) > 0 || result.err != nil {
			if !t.sendRead(raw, result) {
				return
			}
		}
		if result.err != nil {
			return
		}
		if t.stopped() {
			return
		}
	}
}

func (t *Terminal) stopped() bool {
	select {
	case <-t.stop:
		return true
	default:
		return false
	}
}

func (t *Terminal) sendRead(raw chan<- readResult, result readResult) bool {
	select {
	case raw <- result:
		return true
	case <-t.stop:
		return false
	}
}
