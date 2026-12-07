package input_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
)

func TestWheelBatchingChangesStartANewGesture(t *testing.T) {
	for _, test := range []struct {
		name   string
		before input.Wheel
		after  input.Wheel
		want   int
	}{
		{"single report to batched", input.Wheel{Reports: 1, Rows: 3, Trackpad: 15}, input.Wheel{Reports: 3, Rows: 3, Trackpad: 15}, 1},
		{"batched to single report", input.Wheel{Reports: 3, Rows: 3, Trackpad: 15}, input.Wheel{Reports: 1, Rows: 3, Trackpad: 15}, 3},
		{"single report to default batching", input.Wheel{Reports: 1, Rows: 3, Trackpad: 15}, input.Wheel{Rows: 3, Trackpad: 15}, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			var accumulator input.WheelAccumulator
			at := time.Unix(1, 0)
			for report := range 4 {
				accumulator.Accumulate(down(test.before, at.Add(time.Duration(report)*time.Millisecond)))
			}
			if got := accumulator.Accumulate(down(test.after, at.Add(4*time.Millisecond))); got != test.want {
				t.Fatalf("first report under new batching moved %d rows, want %d", got, test.want)
			}
		})
	}
}

func TestWheelCalibrationKeepsFractionalRowsAndCurrentBatchingEvidence(t *testing.T) {
	t.Run("fractional rows", func(t *testing.T) {
		var accumulator input.WheelAccumulator
		if got := accumulator.Accumulate(down(input.Wheel{Reports: 2, Rows: 1}, time.Time{})); got != 0 {
			t.Fatalf("partial row moved %d rows", got)
		}
		if got := accumulator.Accumulate(down(input.Wheel{Reports: 1, Rows: 1}, time.Time{})); got != 1 {
			t.Fatalf("new profile moved %d rows, want 1", got)
		}
		if got := accumulator.Accumulate(down(input.Wheel{Reports: 2, Rows: 1}, time.Time{})); got != 1 {
			t.Fatalf("batching change lost a fractional row: got %d, want 1", got)
		}
	})
	for _, reports := range []int{0, 1, 3} {
		t.Run("equivalent batching "+strconv.Itoa(reports), func(t *testing.T) {
			var accumulator input.WheelAccumulator
			profile := input.Wheel{Reports: reports, Rows: 3, Trackpad: 15}
			at := time.Unix(1, 0)
			for report := range 4 {
				accumulator.Accumulate(down(profile, at.Add(time.Duration(report)*time.Millisecond)))
			}
			if reports == 0 {
				profile.Reports = 3
			}
			profile.Rows = 6
			want := 2
			if reports == 1 {
				want = 5
			}
			if got := accumulator.Accumulate(down(profile, at.Add(4*time.Millisecond))); got != want {
				t.Fatalf("unchanged batching moved %d rows, want %d", got, want)
			}
		})
	}
}

// down is one downward wheel report from a terminal batching as wheel does.
func down(wheel input.Wheel, at time.Time) input.Mouse {
	return input.Mouse{Action: input.WheelDown, At: at, Wheel: wheel}
}

// TestOtherMouseActionsCannotAdvanceGestureEvidence: a scroll view hands its
// accumulator every mouse report it sees, so only wheel reports may count as
// evidence of how fast a gesture arrives.
func TestOtherMouseActionsCannotAdvanceGestureEvidence(t *testing.T) {
	profile := input.Wheel{Reports: 1, Rows: 3, Trackpad: 15}
	at := time.Unix(1, 0)
	moved := func(at time.Time) input.Mouse {
		return input.Mouse{Action: input.MouseMove, At: at, Wheel: profile}
	}
	t.Run("cannot keep an old gesture alive", func(t *testing.T) {
		var accumulator input.WheelAccumulator
		for report := range 4 {
			accumulator.Accumulate(down(profile, at.Add(time.Duration(report)*time.Millisecond)))
		}
		for tick := 1; tick <= 4; tick++ {
			if got := accumulator.Accumulate(moved(at.Add(time.Duration(tick) * 100 * time.Millisecond))); got != 0 {
				t.Fatalf("a pointer move scrolled %d rows", got)
			}
		}
		if got := accumulator.Accumulate(down(profile, at.Add(500*time.Millisecond))); got != 3 {
			t.Fatalf("pointer moves kept the old swipe alive: moved %d rows, want 3", got)
		}
	})
	t.Run("cannot begin a later gesture", func(t *testing.T) {
		var accumulator input.WheelAccumulator
		accumulator.Accumulate(moved(at))
		rows := 0
		for report := range 3 {
			rows = accumulator.Accumulate(down(profile, at.Add(150*time.Millisecond+time.Duration(report)*time.Millisecond)))
		}
		if rows != 5 {
			t.Fatalf("a pointer move changed the later swipe's origin: moved %d rows, want 5", rows)
		}
	})
}
