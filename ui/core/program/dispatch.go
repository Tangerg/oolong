package program

import (
	"cmp"
	"errors"
	"sync"

	"github.com/Tangerg/oolong/ui/internal/fifo"
)

var (
	ErrQueueFull = errors.New("program: action queue is full")
	// ErrCapacity refuses a task, a clock or a stream before it starts.
	ErrCapacity = errors.New("program: asynchronous resource capacity exhausted")
)

// Dispatcher hands work to the UI goroutine. It never waits and is safe for concurrent use.
type Dispatcher struct{ tasks *taskQueue }

const (
	maxTasksPerTurn         = 64
	defaultActionCapacity   = 256
	defaultResourceCapacity = 64
)

type queuedTask struct {
	fn   func() bool
	slot *reservation
}

type taskQueue struct {
	mu                         sync.Mutex
	tasks                      fifo.Queue[queuedTask]
	wake                       chan struct{}
	done                       chan struct{}
	refresh, stopped           bool
	ordinary, resources        int
	capacity, resourceCapacity int
	nextTask                   uint64 // assigned on the UI goroutine
	disposals                  sync.WaitGroup
	disposalErr                error
}

// A zero capacity means the default.
func newTaskQueue(actions, resources int) *taskQueue {
	return &taskQueue{
		wake: make(chan struct{}, 1), done: make(chan struct{}),
		capacity:         cmp.Or(actions, defaultActionCapacity),
		resourceCapacity: cmp.Or(resources, defaultResourceCapacity),
	}
}

var errNilTask = errors.New("program: Post requires a callback")

func (q *taskQueue) post(fn func()) error {
	if fn == nil {
		return errNilTask
	}
	return q.enqueue(func() bool { fn(); return true })
}

func (q *taskQueue) enqueue(fn func() bool) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		return ErrStopped
	}
	if q.ordinary >= q.capacity {
		return ErrQueueFull
	}
	q.tasks.Push(queuedTask{fn: fn})
	q.ordinary++
	q.signal()
	return nil
}

// requestFrame takes no action slot.
func (q *taskQueue) requestFrame() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		return
	}
	q.refresh = true
	q.signal()
}

// reservation is the place in the queue promised to an accepted task, which other actions
// cannot take. A closed one counts until it leaves the queue.
type reservation struct {
	queue          *taskQueue
	fn             func() bool
	queued, closed bool
}

func (q *taskQueue) reserve() (*reservation, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		return nil, ErrStopped
	}
	if q.resources >= q.resourceCapacity {
		return nil, ErrCapacity
	}
	q.resources++
	return &reservation{queue: q}, nil
}

func (r *reservation) post(fn func() bool) bool {
	q := r.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped || r.closed {
		return false
	}
	r.fn = fn
	if !r.queued {
		r.queued = true
		q.tasks.Push(queuedTask{slot: r})
	}
	q.signal()
	return true
}

func (r *reservation) close() {
	q := r.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	r.fn = nil
	if !r.queued {
		q.resources--
	}
}

// take returns one turn of work, and whether a frame is due after it. A turn that is full
// leaves the frame to the next.
func (q *taskQueue) take() (tasks []func() bool, refresh bool) {
	q.mu.Lock()
	count := min(q.tasks.Len(), maxTasksPerTurn)
	tasks = make([]func() bool, 0, count)
	for index := range count {
		task := q.tasks.At(index)
		if task.slot == nil {
			q.ordinary--
			tasks = append(tasks, task.fn)
			continue
		}
		slot := task.slot
		slot.queued = false
		if slot.closed {
			q.resources--
			continue
		}
		fn := slot.fn
		slot.fn = nil
		tasks = append(tasks, fn)
	}
	q.tasks.Discard(count)
	if q.refresh && len(tasks) < maxTasksPerTurn {
		refresh, q.refresh = true, false
	}
	more := q.tasks.Len() > 0 || q.refresh
	q.mu.Unlock()
	if more {
		q.signal()
	}
	return tasks, refresh
}

func (q *taskQueue) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *taskQueue) stop() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		return
	}
	q.stopped = true
	for task := range q.tasks.Values() {
		if task.slot != nil {
			task.slot.queued = false
			task.slot.fn = nil
			if task.slot.closed {
				q.resources--
			}
		}
	}
	q.tasks.Clear()
	q.ordinary = 0
	q.refresh = false
	close(q.done)
}

// Post queues fn in order, or fails with [ErrQueueFull] or [ErrStopped]. A nil fn fails.
func (d Dispatcher) Post(fn func()) error {
	if d.tasks == nil {
		return ErrStopped
	}
	return d.tasks.post(fn)
}

// Done closes when no more work is accepted.
func (d Dispatcher) Done() <-chan struct{} {
	if d.tasks == nil {
		return closedSignal
	}
	return d.tasks.done
}

var closedSignal = func() <-chan struct{} { done := make(chan struct{}); close(done); return done }()
