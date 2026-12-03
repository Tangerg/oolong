package program

import (
	"errors"
	"sync"
	"time"
)

// Timer owns one coalesced scheduled callback. Stop revokes a callback that has
// not started; it cannot undo one already running on the UI owner.
// A Timer must not be copied after construction.
type Timer struct {
	once sync.Once
	done chan struct{}
	slot *reservation
}

// Stop revokes callbacks that have not started and releases reserved capacity.
// A nil Timer is one that was never scheduled, so there is nothing to stop.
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

// After reserves one delivery before starting the clock. A nonpositive delay
// schedules the next owner turn; closing scope revokes that delivery.
func (s *Scope) After(delay time.Duration, fn func()) (*Timer, error) {
	return s.schedule(delay, false, fn)
}

// Every coalesces missed ticks into one reserved callback rather than replaying
// a backlog. The interval must be positive and the callback must not block.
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
