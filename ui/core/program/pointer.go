package program

import (
	"errors"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// PointerSource is an input source that also has pointer input from outside the terminal.
// capture ties a report to the frame that was on display. The source must call it when it
// accepts a report, before buffering, and must not send a zero result. Pointer input,
// Events and repaint requests keep one order.
//
// BindPointerInput and the function it returns run on the reader and must not block. That
// function runs once, when the reader ends, and capture must not be called after it.
// Closing the channel does not end the other input.
type PointerSource interface {
	BindPointerInput(capture func(input.Mouse, uint64) scene.CapturedInput) (<-chan scene.CapturedInput, func(), error)
}

func bindPointerInput(root *scene.Root, environment Environment, source input.Source) (<-chan scene.CapturedInput, func(), error) {
	pointers, ok := source.(PointerSource)
	if !ok {
		return nil, nil, nil
	}
	capture := func(mouse input.Mouse, sequence uint64) scene.CapturedInput {
		return root.CapturePresentedInput(environment.batched(mouse), sequence)
	}
	stream, release, err := pointers.BindPointerInput(capture)
	if err == nil && (stream == nil || release == nil) {
		err = errors.New("program: pointer source returned an incomplete binding")
	}
	return stream, release, err
}
