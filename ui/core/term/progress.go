package term

import (
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/Tangerg/oolong/ui/core/ansi"
)

// ProgressState is the state parameter of OSC 9;4.
type ProgressState uint8

const (
	ProgressNone ProgressState = iota
	ProgressNormal
	ProgressError
	ProgressIndeterminate
	ProgressWarning
)

var ErrInvalidProgressState = errors.New("term: invalid progress state")

func (s ProgressState) Validate() error {
	if s > ProgressWarning {
		return fmt.Errorf("%w: %d", ErrInvalidProgressState, s)
	}
	return nil
}

// Progress is an indicator that the terminal shows itself, for example in the taskbar.
// Percent is clamped to 0–100, and ProgressNone and ProgressIndeterminate ignore it.
// The zero value removes the indicator.
type Progress struct {
	State   ProgressState
	Percent int
}

const fullPercent = 100

func (p Progress) normalized() Progress {
	switch p.State {
	case ProgressNone, ProgressIndeterminate:
		p.Percent = 0
	default:
		p.Percent = min(max(p.Percent, 0), fullPercent)
	}
	return p
}

func (p Progress) sequence() string {
	p = p.normalized()
	state := progressPrefix + strconv.Itoa(int(p.State))
	switch p.State {
	case ProgressNone, ProgressIndeterminate:
		return state + commandEnd
	default:
		return state + ";" + strconv.Itoa(p.Percent) + commandEnd
	}
}

var progressPrefix = ansi.OSCPrefix(ansi.OSCNotify) + ansi.OSC9Progress

const progressKeepalive = time.Second

// taskProgress repeats the progress while it is active, because some terminals remove
// an indicator that is not refreshed.
type taskProgress struct {
	mu        sync.Mutex
	published Progress  // The last value the writer accepted.
	pending   *Progress // A value to send once the terminal is back.
	paused    bool

	wake chan struct{}
	done chan struct{}
}

func newTaskProgress() *taskProgress {
	return &taskProgress{wake: make(chan struct{}, 1), done: make(chan struct{})}
}

func (p *taskProgress) to(next Progress, queue func([]byte) (uint64, error)) error {
	if err := next.State.Validate(); err != nil {
		return err
	}
	next = next.normalized()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pending == nil && next == p.published {
		return nil
	}
	switch {
	case next.State == ProgressNone && p.published.State == ProgressNone:
		p.pending = nil
	case p.paused:
		p.pending = new(next)
	default:
		if err := p.publishLocked(next, queue); err != nil {
			return err
		}
	}
	p.signal()
	return nil
}

// pause returns only when no keepalive is being written.
func (p *taskProgress) pause() {
	p.mu.Lock()
	p.paused = true
	if p.pending == nil && p.published.State != ProgressNone {
		p.pending = new(p.published)
	}
	p.mu.Unlock()
	p.signal()
}

func (p *taskProgress) restore(queue func([]byte) (uint64, error)) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.paused = false
	defer p.signal()
	if p.pending == nil {
		return nil
	}
	return p.publishLocked(*p.pending, queue)
}

// leave keeps published, because queueing the sequence can still fail.
func (p *taskProgress) leave() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.published.State == ProgressNone {
		return ""
	}
	return Progress{}.sequence()
}

func (p *taskProgress) signal() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *taskProgress) run(stop <-chan struct{}, queue func([]byte) (uint64, error)) {
	defer close(p.done)
	var ticker *time.Ticker
	var ticks <-chan time.Time
	defer func() {
		if ticker != nil {
			ticker.Stop()
		}
	}()

	for {
		select {
		case <-p.wake:
		case <-ticks:
			if !p.repeat(queue) {
				return
			}
		case <-stop:
			return
		}

		p.mu.Lock()
		_, active := p.refreshLocked()
		p.mu.Unlock()
		switch {
		case active && ticker == nil:
			ticker = time.NewTicker(progressKeepalive)
			ticks = ticker.C
		case !active && ticker != nil:
			ticker.Stop()
			ticker = nil
			ticks = nil
		}
	}
}

func (p *taskProgress) repeat(queue func([]byte) (uint64, error)) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if next, ok := p.refreshLocked(); ok {
		err := p.publishLocked(next, queue)
		return err == nil || err == ErrQueueFull //nolint:errorlint // Only a bare capacity refusal can be retried. Transport failures may wrap it.
	}
	return true
}

// refreshLocked returns what to repeat. A removal counts until the writer accepts it.
func (p *taskProgress) refreshLocked() (Progress, bool) {
	if p.paused {
		return Progress{}, false
	}
	if p.pending != nil {
		return *p.pending, true
	}
	return p.published, p.published.State != ProgressNone
}

// publishLocked keeps the value that the terminal shows if the writer refuses the next.
func (p *taskProgress) publishLocked(next Progress, queue func([]byte) (uint64, error)) error {
	if _, err := queue([]byte(next.sequence())); err != nil {
		return err
	}
	p.published = next
	p.pending = nil
	return nil
}

// SetProgress changes the terminal's progress indicator. A terminal that has none
// ignores it. An unknown state returns [ErrInvalidProgressState] and changes nothing.
// Once the writer has failed, every call returns that failure.
func (t *Terminal) SetProgress(progress Progress) error {
	if err := t.writer.ordinaryError(); err != nil {
		return err
	}
	return t.task.to(progress, t.writer.Queue)
}
