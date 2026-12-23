package program

import (
	"errors"
	"sync"
	"time"
)

// Timer is a scheduled callback. A Timer must not be copied after construction.
type Timer struct {
	once sync.Once
	done chan struct{}
	slot *reservation
}

// Stop revokes a callback that has not begun. A nil Timer has nothing to stop.
func (t *Timer) Stop() {
	if t == nil {
		return
	}
	t.once.Do(func() { close(t.done); t.slot.close() })
}

func (t *Timer) stopped() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

// After calls fn on the UI goroutine after delay, or on its next turn if delay is not
// positive. Closing the scope revokes the call.
func (s *Scope) After(delay time.Duration, fn func()) (*Timer, error) {
	return s.schedule(delay, false, fn)
}

// Every calls fn on the UI goroutine at every interval. Ticks that were missed become one
// call. fn must not block.
func (s *Scope) Every(interval time.Duration, fn func()) (*Timer, error) {
	if interval <= 0 {
		return nil, errors.New("program: repeating interval must be positive")
	}
	return s.schedule(interval, true, fn)
}

func (s *Scope) schedule(delay time.Duration, repeat bool, fn func()) (*Timer, error) {
	if fn == nil {
		return nil, errors.New("program: timer requires callback")
	}
	slot, err := s.reserve()
	if err != nil {
		return nil, err
	}
	timer := &Timer{done: make(chan struct{}), slot: slot}
	deliver := func() bool {
		if timer.stopped() || !s.eligible() {
			return false
		}
		if !repeat {
			defer timer.Stop()
		}
		fn()
		return true
	}
	go timer.run(s, delay, repeat, deliver)
	return timer, nil
}

func (t *Timer) run(scope *Scope, delay time.Duration, repeat bool, deliver func() bool) {
	clock := time.NewTimer(delay)
	defer clock.Stop()
	defer t.Stop()
	for {
		select {
		case <-scope.ctx.Done():
			return
		case <-t.done:
			return
		case <-clock.C:
			if !t.slot.post(deliver) {
				return
			}
			if repeat {
				clock.Reset(delay)
			}
		}
	}
}
