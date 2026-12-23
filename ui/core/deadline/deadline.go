// Package deadline wakes a waiting loop at absolute times.
package deadline

import "time"

// Timer belongs to one goroutine.
type Timer struct{ timer *time.Timer }

// NewTimer returns a disarmed timer. The caller must stop it when done.
func NewTimer() *Timer {
	timer := time.NewTimer(0)
	// Stop and Reset leave no stale value in a timer channel.
	timer.Stop()
	return &Timer{timer: timer}
}

// Schedule arms the timer for at, or disarms it when waiting is false. A time already
// past fires at once.
func (t *Timer) Schedule(at time.Time, waiting bool) {
	if !waiting {
		t.timer.Stop()
		return
	}
	t.timer.Reset(max(time.Until(at), 0))
}

func (t *Timer) Channel() <-chan time.Time { return t.timer.C }

func (t *Timer) Stop() { t.timer.Stop() }
