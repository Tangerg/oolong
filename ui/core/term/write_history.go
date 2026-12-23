package term

import (
	"sync"
	"time"
)

// writeHistory tells which frames the terminal had received at a given time. During a
// write, nobody knows how much of the frame has arrived.
type writeHistory struct {
	mu               sync.RWMutex
	opened           time.Time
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
	*h.record(sequence) = record
}

// record treats the slots as a ring, in which a new sequence overwrites the oldest.
func (h *writeHistory) record(sequence uint64) *writeRecord {
	return &h.records[(sequence-1)%uint64(len(h.records))]
}

func (h *writeHistory) complete(sequence uint64, at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.completeLocked(sequence, at)
}

func (h *writeHistory) completeLocked(sequence uint64, at time.Time) {
	if sequence != h.written+1 {
		return
	}
	h.record(sequence).completed = at
	h.written = sequence
}

func (h *writeHistory) latest() uint64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.written
}

func (h *writeHistory) now() (uint64, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.started != h.written {
		return 0, false
	}
	return h.written, true
}

func (h *writeHistory) at(at, now time.Time) (uint64, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if at.IsZero() || !at.After(h.opened) || at.After(now) {
		return 0, false
	}
	evicted := h.started - uint64(len(h.records))
	for seq := h.started; seq > evicted; seq-- {
		record := h.record(seq)
		if at.Before(record.started) {
			continue
		}
		if record.completed.IsZero() || !at.After(record.completed) {
			return 0, false
		}
		return seq, true
	}
	return 0, evicted == 0
}
