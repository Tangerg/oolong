package term

import (
	"testing"
	"time"
)

// extent is an answer of writeHistory.at.
type extent struct {
	written, begun uint64
	known          bool
}

func checkExtent(t *testing.T, h *writeHistory, at, now time.Time, want extent) {
	t.Helper()
	written, begun, known := h.at(at, now)
	if got := (extent{written, begun, known}); got != want {
		t.Errorf("at %v the output had come to %+v, want %+v", at, got, want)
	}
}

func TestWriteHistoryBoundsWhatWasShown(t *testing.T) {
	start := time.Unix(100, 0)
	at := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }
	now := at(10)
	history := &writeHistory{opened: start, limit: 2}
	history.begin(1, at(1))
	history.complete(1, at(2))
	history.begin(2, at(4))
	checkExtent(t, history, at(-1), now, extent{})
	checkExtent(t, history, at(0), now, extent{})
	checkExtent(t, history, at(0).Add(time.Nanosecond), now, extent{0, 0, true})
	checkExtent(t, history, at(1), now, extent{0, 1, true})
	checkExtent(t, history, at(2), now, extent{0, 1, true})
	checkExtent(t, history, at(3), now, extent{1, 1, true})
	checkExtent(t, history, at(4), now, extent{1, 2, true})
	checkExtent(t, history, at(5), now, extent{1, 2, true})
	checkExtent(t, history, at(11), now, extent{})
	history.complete(2, at(6))
	checkExtent(t, history, at(6), now, extent{1, 2, true})
	checkExtent(t, history, at(7), now, extent{2, 2, true})

	history.begin(3, at(8))
	history.complete(3, at(9))
	if history.latest() != 3 || len(history.records) != 2 {
		t.Fatalf("history=%+v", history.records)
	}
	checkExtent(t, history, at(3), now, extent{})
	// The first write has been forgotten, and it may have ended just when the second began.
	checkExtent(t, history, at(4), now, extent{})
	checkExtent(t, history, at(5), now, extent{1, 2, true})
	checkExtent(t, history, at(7), now, extent{2, 2, true})
}

func TestWriteHistoryCannotOrderWritesAtTheSameInstant(t *testing.T) {
	start := time.Unix(100, 0)
	history := &writeHistory{opened: start, limit: 3}
	history.begin(1, start.Add(time.Second))
	history.complete(1, start.Add(2*time.Second))
	boundary := start.Add(4 * time.Second)
	for _, sequence := range []uint64{2, 3} {
		history.begin(sequence, boundary)
		history.complete(sequence, boundary)
	}
	now := boundary.Add(time.Second)
	checkExtent(t, history, boundary, now, extent{1, 3, true})
	checkExtent(t, history, boundary.Add(-time.Nanosecond), now, extent{1, 1, true})
	checkExtent(t, history, boundary.Add(time.Nanosecond), now, extent{3, 3, true})
}

func TestWriteHistoryCannotCertifyPastADeliveryFailure(t *testing.T) {
	start := time.Unix(100, 0)
	at := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }
	history := &writeHistory{opened: start, limit: 3}
	history.begin(1, at(1))
	history.complete(1, at(2))
	history.begin(2, at(4))
	history.fail(at(6))
	history.begin(3, at(7))
	history.complete(3, at(8))
	history.fail(at(9))
	if history.latest() != 1 {
		t.Fatal("later control output vouched for an earlier failed frame")
	}
	if written, known := history.now(); known {
		t.Fatalf("a failed delivery left %d in force", written)
	}
	now := at(12)
	checkExtent(t, history, at(3), now, extent{1, 1, true})
	checkExtent(t, history, at(5), now, extent{1, 2, true})
	for _, after := range []int{6, 7, 8, 10} {
		checkExtent(t, history, at(after), now, extent{})
	}
}

func TestWriteHistoryCurrentObservationUsesCompletionOrder(t *testing.T) {
	for _, boundary := range []time.Time{{}, time.Unix(100, 0)} {
		history := &writeHistory{opened: boundary, limit: 2}
		check := func(want uint64, settled bool) {
			t.Helper()
			if sequence, known := history.now(); sequence != want || known != settled {
				t.Fatalf("current prefix = (%d, %t), want (%d, %t)", sequence, known, want, settled)
			}
		}
		check(0, true)
		history.begin(1, boundary)
		check(0, false)
		history.complete(1, boundary)
		check(1, true)
		// At this resolution of the clock the input may have come first.
		checkExtent(t, history, boundary, boundary, extent{})
		history.begin(2, boundary)
		check(0, false)
	}
}

func TestWriteHistoryReusesSlotsWithoutRevivingEvictedEvidence(t *testing.T) {
	opened := time.Unix(100, 0)
	at := func(tick uint16) time.Time { return opened.Add(time.Duration(tick) * time.Second) }
	now := at(100)
	for _, limit := range []uint16{1, 3, 8} {
		history := &writeHistory{opened: opened, limit: int(limit)}
		for seq := uint16(1); seq <= 30; seq++ {
			history.begin(uint64(seq), at(3*seq))
			checkExtent(t, history, at(3*seq+2), now, extent{uint64(seq) - 1, uint64(seq), true})
			history.complete(uint64(seq), at(3*seq+1))
			for earlier := uint16(1); earlier <= seq; earlier++ {
				var want extent
				if seq-earlier < limit {
					want = extent{uint64(earlier), uint64(earlier), true}
				}
				checkExtent(t, history, at(3*earlier+2), now, want)
			}
		}
	}
}
