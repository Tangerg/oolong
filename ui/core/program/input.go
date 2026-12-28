package program

import (
	"cmp"
	"context"
	"errors"
	"runtime"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// ErrInvalidInput means that an event did not pass [input.Validate].
var ErrInvalidInput = errors.New("program: input source returned an invalid event")

var ErrInputTooLarge = errors.New("program: input event exceeds queue byte budget")

const defaultInputEventCapacity = 256

// A repaint request takes queue budget as well, which bounds a flood of them.
const repaintRequestBytes = 1

// ownerInput is an event, or a repaint request among them if repaint is set.
type ownerInput struct {
	event   scene.CapturedInput
	repaint *repaintRequest
}

func (i ownerInput) byteSize() int {
	if i.repaint != nil {
		return repaintRequestBytes
	}
	return i.event.ByteSize()
}

// The reader captures the written layout before it waits for the UI goroutine. The queue
// is finite and makes the reader wait instead of dropping a key or a gesture.
type inputPipe struct {
	events   chan ownerInput
	consumed chan int
	// pressure asks the reader whether it holds input that the queue cannot take.
	pressure chan chan<- bool
	done     chan struct{}
	result   func() error // Handed to the UI goroutine by closing events.
	// Only the reader changes the byte budget. The UI goroutine asks it to check again
	// while a repaint keeps the queue from being read.
	pendingBytes int
	byteLimit    int
}

// inputCapture ties input to the layout that was shown when it arrived.
type inputCapture struct {
	root        *scene.Root
	environment Environment
	writtenAt   func(at time.Time) (written, begun uint64, known bool)
}

// physical applies the session's batching before the root captures a wheel report.
func (c inputCapture) physical(event input.Event) scene.CapturedInput {
	if mouse, isMouse := event.(input.Mouse); isMouse {
		event = c.environment.batched(mouse)
	}
	return c.root.CaptureInput(event, c.writtenAt)
}

func (c inputCapture) presented(mouse input.Mouse, sequence uint64) scene.CapturedInput {
	return c.root.CapturePresentedInput(c.environment.batched(mouse), sequence)
}

func newInputPipe(ctx context.Context, capture inputCapture, source input.Source, events <-chan input.Event, cfg Config) *inputPipe {
	count := cmp.Or(cfg.InputEvents, defaultInputEventCapacity)
	bytes := cmp.Or(cfg.InputBytes, input.MaxDecodedEventBytes)
	p := &inputPipe{
		events: make(chan ownerInput, count), consumed: make(chan int, count+1),
		pressure: make(chan chan<- bool), done: make(chan struct{}), byteLimit: bytes,
	}
	var repaints <-chan func(int, int, error)
	if source, ok := source.(RepaintSource); ok {
		repaints = source.Repaints()
	}
	go func() {
		defer close(p.done)
		defer close(p.events)
		completed := false
		defer func() {
			if completed {
				return
			}
			// The host's callbacks run on the reader, but their panic must unwind Run and its
			// cleanup.
			if cause := recover(); cause != nil {
				p.result = func() error { panic(cause) }
			} else {
				p.result = func() error { runtime.Goexit(); return nil }
			}
		}()
		p.receive(ctx, capture, source, events, repaints)
		completed = true
	}()
	return p
}

func (p *inputPipe) receive(ctx context.Context, capture inputCapture, source input.Source, events <-chan input.Event, repaints <-chan func(int, int, error)) {
	pointers, release, err := bindPointerInput(source, capture)
	if release != nil {
		defer release()
	}
	if err != nil {
		p.result = func() error { return err }
		return
	}
	for {
		var item ownerInput
		select {
		case <-ctx.Done():
			return
		case n := <-p.consumed:
			p.pendingBytes -= n
			continue
		case reply, ok := <-repaints:
			if !ok {
				repaints = nil
				continue
			}
			item = ownerInput{repaint: &repaintRequest{reply: reply}}
		case captured, ok := <-pointers:
			if !ok {
				pointers = nil
				continue
			}
			item = ownerInput{event: captured}
		case event, ok := <-events:
			if !ok {
				p.result = source.Err
				return
			}
			item = ownerInput{event: capture.physical(event)}
		}
		switch size := item.byteSize(); {
		case size == 0:
			p.result = func() error { return ErrInvalidInput }
			return
		case size > p.byteLimit:
			p.result = func() error { return ErrInputTooLarge }
			return
		}
		if !p.deliver(ctx, item) {
			return
		}
	}
}

func (p *inputPipe) deliver(ctx context.Context, item ownerInput) bool {
	sent := false
	for !sent {
		select {
		case <-ctx.Done():
			return false
		case n := <-p.consumed:
			p.pendingBytes -= n
		case p.outputFor(item) <- item:
			sent = true
		case reply := <-p.pressure:
			// The UI goroutine waits for this answer, so no new credit can arrive. Take what
			// is there first: the queue may have room again.
			p.collectCredits()
			select {
			case p.outputFor(item) <- item:
				sent = true
			default:
			}
			blocked := !sent
			reply <- blocked
		}
	}
	p.pendingBytes += item.byteSize()
	return true
}

func (p *inputPipe) outputFor(item ownerInput) chan<- ownerInput {
	if item.byteSize() > p.byteLimit-p.pendingBytes {
		return nil
	}
	return p.events
}

func (p *inputPipe) collectCredits() {
	for {
		select {
		case n := <-p.consumed:
			p.pendingBytes -= n
		default:
			return
		}
	}
}

// Taking the result before running external code keeps the end of input and the shutdown
// from settling it twice.
func (p *inputPipe) takeResult() error {
	result := p.result
	p.result = nil
	if result == nil {
		return nil
	}
	return result()
}
