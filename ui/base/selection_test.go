package base_test

import (
	"image"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestClicksCountAGesture(t *testing.T) {
	var c base.Clicks
	start := time.Unix(0, 0)
	at := image.Pt(10, 4)

	if got := c.Press(input.Mouse{Pos: at, At: start}); got != 1 {
		t.Errorf("the first press is %d, want 1", got)
	}
	if got := c.Press(input.Mouse{Pos: at, At: start.Add(100 * time.Millisecond)}); got != 2 {
		t.Errorf("a press soon after is %d, want 2", got)
	}
	if got := c.Press(input.Mouse{Pos: at, At: start.Add(200 * time.Millisecond)}); got != 3 {
		t.Errorf("a third is %d, want 3", got)
	}
	if got := c.Press(input.Mouse{Pos: at, At: start.Add(2 * time.Second)}); got != 1 {
		t.Errorf("a press long after is %d, want 1", got)
	}
}

func TestClicksStartANewRunWhenTimeMovesBackwards(t *testing.T) {
	var clicks base.Clicks
	at := image.Pt(10, 4)
	later := time.Unix(10, 0)
	clicks.Press(input.Mouse{Pos: at, At: later})
	if got := clicks.Press(input.Mouse{Pos: at, At: later.Add(-time.Second)}); got != 1 {
		t.Fatalf("press in an earlier clock epoch is %d, want a new run", got)
	}
}

func TestClicksBreakWhenThePointerMoves(t *testing.T) {
	var c base.Clicks
	start := time.Unix(0, 0)
	c.Press(input.Mouse{Pos: image.Pt(10, 4), At: start})
	if got := c.Press(input.Mouse{Pos: image.Pt(30, 4), At: start.Add(50 * time.Millisecond)}); got != 1 {
		t.Errorf("a press elsewhere is %d, want 1", got)
	}
}

func TestClicksCannotWrapDistantCoordinatesTogether(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	minInt := -maxInt - 1
	var clicks base.Clicks
	start := time.Unix(0, 0)
	clicks.Press(input.Mouse{Pos: image.Pt(maxInt, maxInt), At: start})
	if got := clicks.Press(input.Mouse{
		Pos: image.Pt(minInt, minInt), At: start.Add(time.Millisecond),
	}); got != 1 {
		t.Fatalf("opposite coordinate extremes formed click run %d, want a new run", got)
	}
}

func TestClicksAllowAHandThatDrifts(t *testing.T) {
	var c base.Clicks
	start := time.Unix(0, 0)
	c.Press(input.Mouse{Pos: image.Pt(10, 4), At: start})
	if got := c.Press(input.Mouse{Pos: image.Pt(11, 5), At: start.Add(50 * time.Millisecond)}); got != 2 {
		t.Errorf("a press one cell away is %d, want 2", got)
	}
}

func TestClicksTakeTheirOwnInterval(t *testing.T) {
	c := base.Clicks{Within: 10 * time.Millisecond}
	start := time.Unix(0, 0)
	c.Press(input.Mouse{Pos: image.Pt(0, 0), At: start})
	if got := c.Press(input.Mouse{Pos: image.Pt(0, 0), At: start.Add(50 * time.Millisecond)}); got != 1 {
		t.Errorf("a press past the interval is %d, want 1", got)
	}
}

func TestClicksReset(t *testing.T) {
	var c base.Clicks
	start := time.Unix(0, 0)
	c.Press(input.Mouse{Pos: image.Pt(0, 0), At: start})
	c.Reset()
	if got := c.Press(input.Mouse{Pos: image.Pt(0, 0), At: start.Add(time.Millisecond)}); got != 1 {
		t.Errorf("the press after a reset is %d, want 1", got)
	}
}

func TestClicksBreakWhenThePointerMovesUpAndLeft(t *testing.T) {
	var c base.Clicks
	start := time.Unix(0, 0)
	c.Press(input.Mouse{Pos: image.Pt(10, 4), At: start})
	if got := c.Press(input.Mouse{Pos: image.Pt(4, 1), At: start.Add(50 * time.Millisecond)}); got != 1 {
		t.Errorf("a press up and to the left is %d, want 1", got)
	}
}
