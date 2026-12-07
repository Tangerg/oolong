package input_test

import (
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/termenv"
)

func env(vars map[string]string) termenv.Lookup {
	return func(name string) (string, bool) {
		value, ok := vars[name]
		return value, ok
	}
}

// TestWheelForKnowsWhoSendsWhat is the whole problem. A wheel report carries no
// magnitude, so a fixed number of rows per report moves three times as far on one
// terminal as on another and there is no way to ask.
func TestWheelForKnowsWhoSendsWhat(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		want input.Wheel
	}{
		{name: "nothing said", env: map[string]string{}, want: input.Wheel{}},
		{
			name: "an unknown terminal",
			env:  map[string]string{"TERM": "xterm-256color"},
			want: input.Wheel{},
		},

		// One report to a notch.
		{
			name: "iTerm2",
			env:  map[string]string{"TERM_PROGRAM": "iTerm.app"},
			want: input.Wheel{Reports: 1, Rows: 1, Trackpad: 3},
		},
		{
			name: "iTerm2 across an ssh hop",
			env:  map[string]string{"LC_TERMINAL": "iTerm2"},
			want: input.Wheel{Reports: 1, Rows: 1, Trackpad: 3},
		},
		{
			name: "an editor's embedded terminal",
			env:  map[string]string{"TERM_PROGRAM": "vscode"},
			want: input.Wheel{Reports: 1, Rows: 3, Trackpad: 15},
		},

		// Three reports to a notch.
		{
			name: "Apple Terminal",
			env:  map[string]string{"TERM_PROGRAM": "Apple_Terminal"},
			want: input.Wheel{Reports: 3, Rows: 3, Trackpad: 3},
		},
		{
			name: "kitty by its own variable",
			env:  map[string]string{"KITTY_WINDOW_ID": "1"},
			want: input.Wheel{Reports: 3, Rows: 3, Trackpad: 3},
		},
		{
			name: "alacritty by its socket",
			env:  map[string]string{"ALACRITTY_SOCKET": "/tmp/x"},
			want: input.Wheel{Reports: 3, Rows: 3, Trackpad: 3},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := input.WheelFor(env(tc.env)); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestAMultiplexerAnswersForItself. It reads the reports and writes its own, so
// whatever the outer terminal batched is gone — and its answer replaces rather than
// combines, which is why the check has to come first.
func TestAMultiplexerAnswersForItself(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{name: "tmux by its variable", env: map[string]string{"TMUX": "/tmp/x", "TERM_PROGRAM": "Apple_Terminal"}},
		{name: "tmux by TERM_PROGRAM", env: map[string]string{"TERM_PROGRAM": "tmux"}},
		{name: "screen", env: map[string]string{"STY": "1.pts", "KITTY_WINDOW_ID": "1"}},
		{name: "screen by TERM", env: map[string]string{"TERM": "screen-256color"}},
		{name: "zellij", env: map[string]string{"ZELLIJ": "0", "TERM_PROGRAM": "Apple_Terminal"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := input.Wheel{Reports: 1, Rows: 1, Trackpad: 3}
			if got := input.WheelFor(env(tc.env)); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestWheelForWithNothingToAsk(t *testing.T) {
	if got := input.WheelFor(nil); got != (input.Wheel{}) {
		t.Errorf("got %+v, want the zero value", got)
	}
}

// TestTheZeroWheelIsTheCommonArrangement, which is right on most terminals and wrong
// by at most a factor of three on the rest.
func TestTheZeroWheelIsTheCommonArrangement(t *testing.T) {
	var w input.Wheel
	if got := w.Distance(); got != 1 {
		t.Errorf("a report is worth %v rows, want 1", got)
	}
	// A field left at zero falls back on its own, so a caller can set one and not
	// the other.
	if got := (input.Wheel{Reports: 1}).Distance(); got != 3 {
		t.Errorf("one report to a notch is worth %v rows, want 3", got)
	}
	if got := (input.Wheel{Rows: 6}).Distance(); got != 2 {
		t.Errorf("a six-row notch over three reports is worth %v each, want 2", got)
	}
	// Nonsense falls back rather than dividing by zero or scrolling backwards.
	if got := (input.Wheel{Reports: -4, Rows: -9}).Distance(); got != 1 {
		t.Errorf("got %v, want the fallback", got)
	}
}

// report is one wheel report from a terminal batching as wheel does, sent at when.
// A negative direction is upwards.
func report(wheel input.Wheel, when time.Time, direction int) input.Mouse {
	action := input.WheelDown
	if direction < 0 {
		action = input.WheelUp
	}
	return input.Mouse{Action: action, At: when, Wheel: wheel}
}

// TestAdvanceKeepsWhatAReportWasWorth is why this is a type and not a division. On a
// terminal that sends three reports to a notch worth one row, each is worth a third,
// and rounding each to zero would mean the view never moved while the wheel turned.
func TestAdvanceKeepsWhatAReportWasWorth(t *testing.T) {
	var a input.WheelAccumulator
	third := report(input.Wheel{Reports: 3, Rows: 1}, time.Time{}, 1)

	got := []int{a.Accumulate(third), a.Accumulate(third), a.Accumulate(third), a.Accumulate(third)}
	want := []int{0, 0, 1, 0}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("report by report: %v, want %v — a third of a row each", got, want)
		}
	}
}

func TestAdvanceUpAndDown(t *testing.T) {
	var a input.WheelAccumulator
	wheel := input.Wheel{Reports: 1, Rows: 3}
	if got := a.Accumulate(report(wheel, time.Time{}, -1)); got != -3 {
		t.Errorf("one report up = %d rows, want -3", got)
	}
	if got := a.Accumulate(report(wheel, time.Time{}, 1)); got != 3 {
		t.Errorf("one report down = %d rows, want 3", got)
	}
}

// TestAdvanceDoesNotSpendARowItDidNotEarn. Truncating towards zero means a change of
// direction cannot cross the boundary and hand out a row that was never turned.
func TestAdvanceDoesNotSpendARowItDidNotEarn(t *testing.T) {
	var a input.WheelAccumulator
	wheel := input.Wheel{Reports: 3, Rows: 1}
	down, up := report(wheel, time.Time{}, 1), report(wheel, time.Time{}, -1)

	// Two thirds down, then two thirds back up: nothing moved, and nothing is owed.
	total := a.Accumulate(down) + a.Accumulate(down) + a.Accumulate(up) + a.Accumulate(up)
	if total != 0 {
		t.Errorf("scrolled %d rows for a gesture that came back to where it began", total)
	}
	// And the next full notch is still a whole row.
	if got := a.Accumulate(down) + a.Accumulate(down) + a.Accumulate(down); got != 1 {
		t.Errorf("a notch after that = %d rows, want 1", got)
	}
}

func TestAdvanceReset(t *testing.T) {
	var a input.WheelAccumulator
	third := report(input.Wheel{Reports: 3, Rows: 1}, time.Time{}, 1)
	a.Accumulate(third)
	a.Accumulate(third)
	a.Reset()
	if got := a.Accumulate(third); got != 0 {
		t.Errorf("after a reset the first report gave %d rows, want 0", got)
	}
}

func TestTheZeroAdvanceScrollsOneRowAReport(t *testing.T) {
	var a input.WheelAccumulator
	if got := a.Accumulate(report(input.Wheel{}, time.Time{}, 1)); got != 1 {
		t.Errorf("got %d, want one row", got)
	}
}

// TestWhatTheTerminalSaidOutranksTheEnvironment, because an environment is about the
// terminal a session started from and not the one it is talking to.
func TestWhatTheTerminalSaidOutranksTheEnvironment(t *testing.T) {
	// Started from Apple Terminal, ssh'd somewhere, actually talking to iTerm2.
	stale := map[string]string{"TERM_PROGRAM": "Apple_Terminal"}
	if got := input.WheelFor(env(stale)).Negotiated("iTerm2 3.5.0"); got != (input.Wheel{Reports: 1, Rows: 1, Trackpad: 3}) {
		t.Errorf("= %+v, want iTerm2's one report a notch", got)
	}
	// And a name nobody knows falls back to whatever the environment says.
	if got := input.WheelFor(env(stale)).Negotiated("SomeNewTerminal 1.0"); got != (input.Wheel{Reports: 3, Rows: 3, Trackpad: 3}) {
		t.Errorf("= %+v, want the environment's answer", got)
	}
}

// TestAFingerIsToldFromTheWheelByHowFastItArrives. Both send the same report; only the
// rate is different, which is why a mouse event carries when it came.
func TestAFingerIsToldFromTheWheelByHowFastItArrives(t *testing.T) {
	// An editor's terminal: one report a notch, and it coalesces a swipe hardest, so
	// its two numbers are the ones that differ most.
	profile := input.Wheel{Reports: 1, Rows: 3, Trackpad: 15}
	base := time.Unix(0, 0)

	var wheel input.WheelAccumulator
	turned := 0
	for i := range 4 {
		// A hand turning a wheel: notches a fifth of a second apart.
		turned += wheel.Accumulate(report(profile, base.Add(time.Duration(i)*200*time.Millisecond), 1))
	}
	if turned != 12 {
		t.Errorf("four notches scrolled %d rows, want 12", turned)
	}

	var finger input.WheelAccumulator
	swiped := 0
	for i := range 4 {
		// A finger: reports as fast as the terminal can send them.
		swiped += finger.Accumulate(report(profile, base.Add(time.Duration(i)*8*time.Millisecond), 1))
	}
	if swiped <= turned {
		t.Errorf("four reports of a swipe scrolled %d rows and four notches scrolled %d", swiped, turned)
	}
}

func TestAGestureEndsAndTheNextIsJudgedAfresh(t *testing.T) {
	var a input.WheelAccumulator
	profile := input.Wheel{Reports: 1, Rows: 3, Trackpad: 15}
	base := time.Unix(0, 0)

	// A swipe.
	for i := range 6 {
		a.Accumulate(report(profile, base.Add(time.Duration(i)*8*time.Millisecond), 1))
	}
	// Then, long after, a single notch — which must not be charged at the swipe's rate.
	if got := a.Accumulate(report(profile, base.Add(2*time.Second), 1)); got != 3 {
		t.Errorf("a notch after the swipe scrolled %d rows, want 3", got)
	}
}

// TestATerminalThatBatchesIsNeverAskedTheQuestion. On one that sends three reports a
// notch, a notch already looks like a burst — and the two numbers come to the same
// thing anyway.
func TestATerminalThatBatchesIsNeverAskedTheQuestion(t *testing.T) {
	var a input.WheelAccumulator
	profile := input.Wheel{Reports: 3, Rows: 3, Trackpad: 3}
	base := time.Unix(0, 0)

	rows := 0
	for i := range 6 {
		rows += a.Accumulate(report(profile, base.Add(time.Duration(i)*time.Millisecond), 1))
	}
	if rows != 6 {
		t.Errorf("six reports scrolled %d rows, want 6 — one each", rows)
	}
}

func TestAReportWithNoTimeIsTheWheel(t *testing.T) {
	// Nothing timed it, so there is nothing to tell a finger by.
	var a input.WheelAccumulator
	untimed := report(input.Wheel{Reports: 1, Rows: 3, Trackpad: 15}, time.Time{}, 1)
	for range 6 {
		if got := a.Accumulate(untimed); got != 3 {
			t.Fatalf("an untimed report scrolled %d rows, want the wheel's 3", got)
		}
	}
}

func TestExtremeRowDistancesKeepTheirDirection(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	far := input.Wheel{Reports: 1, Rows: maxInt}
	var a input.WheelAccumulator
	if got := a.Accumulate(report(far, time.Time{}, 1)); got != maxInt {
		t.Fatalf("the largest forward distance advanced %d rows, want %d", got, maxInt)
	}
	if got := a.Accumulate(report(far, time.Time{}, -1)); got >= 0 {
		t.Fatalf("the largest backward distance advanced %d rows, want it backwards", got)
	}
}

func TestAClockMovingBackwardsStartsANewWheelGesture(t *testing.T) {
	var a input.WheelAccumulator
	profile := input.Wheel{Reports: 1, Rows: 3, Trackpad: 15}
	base := time.Unix(10, 0)
	a.Accumulate(report(profile, base, 1))
	a.Accumulate(report(profile, base.Add(8*time.Millisecond), 1))

	if got := a.Accumulate(report(profile, base.Add(-time.Second), 1)); got != 3 {
		t.Fatalf("out-of-order report advanced %d rows, want a fresh wheel notch of 3", got)
	}
}

func TestTrackpadDistanceFallsBackToTheWheel(t *testing.T) {
	// A terminal that says nothing about a finger is taken to treat it like the wheel,
	// which is what nearly all of them do.
	w := input.Wheel{Reports: 1, Rows: 3}
	if got := w.TrackpadDistance(); got != w.Distance() {
		t.Errorf("= %v, want the wheel's %v", got, w.Distance())
	}
}

func TestAFingerSwipingUpwardsIsStillAFinger(t *testing.T) {
	// The direction is not part of the question, so a swipe up counts its reports the
	// same way a swipe down does.
	var a input.WheelAccumulator
	profile := input.Wheel{Reports: 1, Rows: 3, Trackpad: 15}
	base := time.Unix(0, 0)

	rows := 0
	for i := range 6 {
		rows += a.Accumulate(report(profile, base.Add(time.Duration(i)*8*time.Millisecond), -1))
	}
	if rows > -18 {
		t.Errorf("six upward reports scrolled %d rows, want more than six notches' worth", rows)
	}
}

func TestResetForgetsTheGesture(t *testing.T) {
	var a input.WheelAccumulator
	profile := input.Wheel{Reports: 1, Rows: 3, Trackpad: 15}
	base := time.Unix(0, 0)
	for i := range 6 {
		a.Accumulate(report(profile, base.Add(time.Duration(i)*8*time.Millisecond), 1))
	}
	a.Reset()
	if got := a.Accumulate(report(profile, base.Add(50*time.Millisecond), 1)); got != 3 {
		t.Errorf("the first report after a reset scrolled %d rows, want the wheel's 3", got)
	}
}
