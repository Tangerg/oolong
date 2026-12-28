package term

import (
	"cmp"
	"sync"
	"time"
)

// writeHistory tells which frames the terminal had received at a given time. During a
// write, nobody knows how much of the frame has arrived.
type writeHistory struct {
	mu     sync.RWMutex
	opened time.Time
	// failed is when a frame was lost. What is written after it does not count, because the
	// terminal may show anything by then.
	failed           time.Time
	limit            int
	started, written uint64
	records          []writeRecord
}

type writeRecord struct {
	started, completed time.Time
}

func (h *writeHistory) begin(sequence uint64, at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.started = sequence
	record := writeRecord{started: at}
	if len(h.records) < h.limit {
		h.records = append(h.records, record)
		return
	}
	*h.recordLocked(sequence) = record
}

// recordLocked treats the slots as a ring, in which a new sequence overwrites the oldest.
func (h *writeHistory) recordLocked(sequence uint64) *writeRecord {
	return &h.records[(sequence-1)%uint64(len(h.records))]
}

func (h *writeHistory) complete(sequence uint64, at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.completeLocked(sequence, at)
}

func (h *writeHistory) completeLocked(sequence uint64, at time.Time) {
	if !h.failed.IsZero() {
		return
	}
	h.recordLocked(sequence).completed = at
	h.written = sequence
}

// fail keeps the first failure.
func (h *writeHistory) fail(at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.failed.IsZero() {
		h.failed = at
	}
}

func (h *writeHistory) latest() uint64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.written
}

func (h *writeHistory) now() (uint64, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.started != h.written || !h.failed.IsZero() {
		return 0, false
	}
	return h.written, true
}

// at answers for [Writer.WrittenAt]. A write that began or ended at that very instant may
// or may not have.
func (h *writeHistory) at(at, now time.Time) (written, begun uint64, known bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if !at.After(h.opened) || at.After(now) || !h.failed.IsZero() && !at.Before(h.failed) {
		return 0, 0, false
	}
	evicted := h.started - uint64(len(h.records))
	for seq := h.started; seq > evicted; seq-- {
		record := h.recordLocked(seq)
		if at.Before(record.started) {
			continue
		}
		begun = cmp.Or(begun, seq)
		if !record.completed.IsZero() && at.After(record.completed) {
			return seq, begun, true
		}
		if at.After(record.started) {
			// The frame before was complete when this one began.
			return seq - 1, begun, true
		}
	}
	if evicted != 0 {
		return 0, 0, false
	}
	return 0, begun, true
}
