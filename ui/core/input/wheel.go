package input

import (
	"math"
	"time"

	"github.com/Tangerg/oolong/ui/core/termenv"
)

// Wheel is how a terminal batches wheel reports, which the mouse protocol does not say.
// The zero value is three reports and three rows for one notch.
type Wheel struct {
	// Reports is how many reports the terminal sends for one notch.
	Reports int
	// Rows is how far one notch moves a view.
	Rows int
	// Trackpad is how far three reports of continuous scrolling move a view. Terminals
	// differ in how much of a swipe they merge into one report.
	Trackpad int
}

const trackpadReports = 3

const wheelDefault = 3

// Distance is how many rows one wheel report is worth, which can be less than one.
func (w Wheel) Distance() float64 {
	reports, rows := w.effectiveReports(), w.Rows
	if rows <= 0 {
		rows = wheelDefault
	}
	return float64(rows) / float64(reports)
}

// TrackpadDistance is how many rows one report of continuous scrolling is worth. It is
// [Wheel.Distance] unless Trackpad is set.
func (w Wheel) TrackpadDistance() float64 {
	if w.Trackpad <= 0 {
		return w.Distance()
	}
	return float64(w.Trackpad) / trackpadReports
}

var (
	perNotchWheel = Wheel{Reports: 1, Rows: 1, Trackpad: 3}
	// A terminal inside an editor sends one report per notch and merges a swipe into very
	// few.
	embeddedWheel  = Wheel{Reports: 1, Rows: 3, Trackpad: 15}
	notchRowsWheel = Wheel{Reports: 1, Rows: 3, Trackpad: 3}
	batchedWheel   = Wheel{Reports: 3, Rows: 3, Trackpad: 3}
)

// WheelFor returns the batching the environment implies. A multiplexer sends one report
// per notch, whatever the outer terminal does.
func WheelFor(env termenv.Lookup) Wheel {
	if env.Multiplexed() {
		return perNotchWheel
	}
	if wheel, ok := terminalWheel(env.Terminal()); ok {
		return wheel
	}
	return Wheel{}
}

// Negotiated returns the batching of the terminal a probe named, or w if it is unknown.
func (w Wheel) Negotiated(name string) Wheel {
	if wheel, ok := terminalWheel(termenv.Recognize(name)); ok {
		return wheel
	}
	return w
}

func terminalWheel(terminal termenv.Terminal) (Wheel, bool) {
	switch terminal {
	case termenv.ITerm2, termenv.WezTerm, termenv.Mintty:
		return perNotchWheel, true
	case termenv.VSCode, termenv.Cursor, termenv.Windsurf:
		return embeddedWheel, true
	case termenv.Zed:
		return notchRowsWheel, true
	case termenv.AppleTerminal, termenv.Ghostty, termenv.Kitty, termenv.Alacritty, termenv.Warp, termenv.Rio:
		return batchedWheel, true
	default:
		return Wheel{}, false
	}
}

// WheelAccumulator turns wheel reports into whole rows and keeps the fraction. The zero
// value is ready.
type WheelAccumulator struct {
	carried float64
	gesture wheelGesture
}

// A report with another batching ends the gesture and keeps the fraction.
type wheelGesture struct {
	began, last time.Time
	reports     int
	batching    int
	finger      bool
}

const (
	// gestureGap separates two notches or swipes.
	gestureGap = 200 * time.Millisecond

	// More than fingerReports reports, each within fingerInterval, come from a trackpad.
	// This is known only for terminals that send one report per notch: with three, a notch
	// is already a burst.
	fingerInterval = 30 * time.Millisecond
	fingerReports  = 2
)

// Accumulate adds a wheel report and returns the whole rows it completes. Any other
// event returns zero and changes nothing. A trackpad sends the same reports as a wheel
// and is told apart by how fast they come. A report without a time counts as the wheel.
func (a *WheelAccumulator) Accumulate(report Mouse) int {
	var direction float64
	switch report.Action {
	case WheelUp:
		direction = -1
	case WheelDown:
		direction = 1
	default:
		return 0
	}
	distance := report.Wheel.Distance()
	if a.gesture.observe(report.At, report.Wheel) {
		distance = report.Wheel.TrackpadDistance()
	}
	a.carried += direction * distance
	// Truncating toward zero keeps a change of direction from spending a row it did not
	// earn.
	rows, remainder := wholeRows(a.carried)
	a.carried = remainder
	return rows
}

// observe reports whether the gesture comes from a trackpad.
func (g *wheelGesture) observe(when time.Time, wheel Wheel) bool {
	if batching := wheel.effectiveReports(); batching != g.batching {
		*g = wheelGesture{batching: batching}
	}
	if when.IsZero() {
		return false
	}
	gap := when.Sub(g.last)
	if g.last.IsZero() || gap < 0 || gap > gestureGap {
		g.began, g.reports, g.finger = when, 0, false
	}
	g.last = when
	g.reports++
	// A finger that slows down is still a finger.
	if !g.finger && g.batching == 1 && g.reports > fingerReports {
		g.finger = withinReportRate(when.Sub(g.began), g.reports)
	}
	return g.finger
}

// Reset drops the fraction and the gesture, for a view that moved by other means.
func (a *WheelAccumulator) Reset() {
	a.carried = 0
	a.gesture = wheelGesture{}
}

// withinReportRate compares elapsed <= reports*interval without the overflow of a long
// gesture.
func withinReportRate(elapsed time.Duration, reports int) bool {
	if elapsed < 0 || reports <= 0 {
		return false
	}
	whole := elapsed / fingerInterval
	allowed := time.Duration(reports)
	return whole < allowed || whole == allowed && elapsed%fingerInterval == 0
}

// A huge distance must not turn around when it is converted.
func wholeRows(distance float64) (int, float64) {
	if distance >= float64(math.MaxInt) {
		return math.MaxInt, 0
	}
	if distance <= float64(math.MinInt) {
		return math.MinInt, 0
	}
	rows := int(distance)
	return rows, distance - float64(rows)
}

func (w Wheel) effectiveReports() int {
	if w.Reports <= 0 {
		return wheelDefault
	}
	return w.Reports
}
