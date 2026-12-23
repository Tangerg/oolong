// Package program runs an interface. It owns the terminal, the frames and the goroutine
// that the interface state belongs to. Other goroutines enter through [Dispatcher], so
// that state needs no locks.
package program

import "errors"

// ErrStopped means that the program ended before it could do the work.
var ErrStopped = errors.New("program: stopped")

// ErrFrameTimeout means that pending frames were not written in time. The display is not
// given away then, because a late frame would land in the output of its next owner.
var ErrFrameTimeout = errors.New("program: frame writer did not drain")

// ErrInvalidFrameSequence means that a host accepted a frame without a usable sequence, so
// nobody can tell when it was written.
var ErrInvalidFrameSequence = errors.New("program: invalid frame writer sequence")

var errAdmissionInterrupted = errors.New("program: writer admission did not return")

// ErrDisplayFailed means that a frame or the transport has failed, so the state of the
// display is unknown.
var ErrDisplayFailed = errors.New("program: display failed")
