// Package present decides when a frame is drawn. Requests coalesce, and no frame is queued
// behind one that is still being written. Its driver owns the clock and the I/O.
package present

import "time"

// debt is what the next frame owes. Requests only raise it, so a plain one cannot replace
// a repaint.
type debt uint8

const (
	noDebt debt = iota
	frameDebt
	repaintDebt
)

// Presenter belongs to one goroutine.
type Presenter struct {
	owed debt

	// queued and written are sequences of the writer. A frame can be written before draw
	// returns its sequence.
	queued, written uint64

	// A driver's clock may stand at zero, so nil means no time.
	drawnAt *time.Time
	dueAt   *time.Time
	// drawing is the time of the frame being drawn. It refuses reentry and paces requests
	// made by that frame.
	drawing *time.Time
}

// Request asks for a frame without pacing.
func (p *Presenter) Request() {
	p.owed = max(p.owed, frameDebt)
	p.dueAt = nil
}

// RequestFull asks for a repaint, because what the terminal shows is unknown.
func (p *Presenter) RequestFull() {
	p.Request()
	p.owed = repaintDebt
}

// RequestBy asks for a frame no sooner than minInterval after the last one, and reports
// whether that time has come. A request that is too soon is still owed, at the time
// [Presenter.DueAt] reports. The earliest time wins.
func (p *Presenter) RequestBy(now time.Time, minInterval time.Duration) bool {
	p.rebaseClock(now)
	if p.owed != noDebt && p.dueAt == nil {
		return true
	}
	p.owed = max(p.owed, frameDebt)
	drawnAt := p.drawnAt
	if p.drawing != nil {
		drawnAt = p.drawing
	}
	if drawnAt != nil {
		deadline := drawnAt.Add(minInterval)
		if p.dueAt == nil || deadline.Before(*p.dueAt) {
			p.dueAt = &deadline
		}
	}
	if p.dueAt != nil && now.Before(*p.dueAt) {
		return false
	}
	p.dueAt = nil
	return true
}

// Present draws the owed frame unless the last one is still being written, and reports
// whether it drew.
//
// draw is told whether to repaint everything, and returns the writer's sequence for its
// output or zero if there was none. The next frame waits for [Presenter.Wrote] to reach
// that sequence, which can happen before draw returns.
//
// If draw fails, the request remains and is due at once, after any output it did queue is
// written. A request made by draw is for a later frame. Present panics if draw calls it.
func (p *Presenter) Present(now time.Time, draw func(full bool) (uint64, error)) (bool, error) {
	if p.drawing != nil {
		panic("present: Present is not reentrant")
	}
	p.rebaseClock(now)
	if p.queued > p.written || p.owed == noDebt {
		return false, nil
	}
	if p.dueAt != nil && now.Before(*p.dueAt) {
		return false, nil
	}
	taken := p.owed
	p.owed, p.dueAt = noDebt, nil
	p.drawing = &now
	completed := false
	defer func() {
		p.drawing = nil
		if !completed {
			p.dueAt = nil
			p.owed = max(p.owed, taken)
		}
	}()
	seq, err := draw(taken == repaintDebt)
	p.queued = max(p.queued, seq)
	if err != nil {
		return false, err
	}
	p.drawnAt = &now
	completed = true
	return true, nil
}

// rebaseClock forgets the deadlines of a clock that was set back.
func (p *Presenter) rebaseClock(now time.Time) {
	if p.drawnAt != nil && now.Before(*p.drawnAt) {
		p.drawnAt = nil
		p.dueAt = nil
	}
}

// Wrote reports that the writer is done with everything up to seq. An older sequence
// changes nothing.
func (p *Presenter) Wrote(seq uint64) {
	p.written = max(p.written, seq)
}

// DueAt is when a paced request may be drawn, if one waits. There is none while a frame is
// being written, because Wrote wakes the driver.
func (p *Presenter) DueAt() (time.Time, bool) {
	if p.dueAt == nil {
		return time.Time{}, false
	}
	return *p.dueAt, p.queued <= p.written
}
