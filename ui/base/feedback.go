package base

import (
	"errors"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

// requestFeedback keeps the error of the user's last request. A callback may start a newer
// one, whose result must stay when the older one returns.
type requestFeedback struct {
	turn *requestTurn
	err  error
}

// requestTurn lasts until the user's next request.
type requestTurn struct{ _ byte }

func (f *requestFeedback) begin() *requestTurn {
	f.turn = new(requestTurn)
	return f.turn
}

func (f *requestFeedback) finish(turn *requestTurn, err error) bool {
	if turn != f.turn {
		return false
	}
	changed := f.err != nil || err != nil
	f.err = err
	return changed
}

// run returns false if request declined with [scene.ErrUnavailable] and had no effect. A
// request around it then keeps its turn.
func (f *requestFeedback) run(element scene.Element, request func() (scene.ActionState, error)) bool {
	requireMutable(element)
	around := f.turn
	turn := f.begin()
	state, err := request()
	if state == scene.Unchanged && errors.Is(err, scene.ErrUnavailable) {
		if f.turn == turn {
			f.turn = around
		}
		return false
	}
	if f.finish(turn, err) || state != scene.Unchanged {
		element.Invalidate()
	}
	return true
}

// settle sets the result of something that is not a request, such as a search.
func (f *requestFeedback) settle(err error) {
	f.begin()
	f.err = err
}

// withFeedback adds the text of err, because an invalid state alone does not say what to do.
func withFeedback(semantic scene.Semantic, err error) scene.Semantic {
	if err == nil {
		return semantic
	}
	semantic.State |= scene.StateInvalid
	if semantic.Description == "" {
		semantic.Description = err.Error()
	} else {
		semantic.Description += "\n" + err.Error()
	}
	return semantic
}

func feedbackRows(err error) int {
	if err != nil {
		return 1
	}
	return 0
}

// feedbackFrame draws err in a row of its own, so that a click on it does not hit the
// content, and returns the rest of the frame.
func feedbackFrame(frame scene.Frame, err error, look Look) scene.Frame {
	width, height := frame.Size()
	rows := feedbackRows(err)
	if rows == 0 || height <= 0 {
		return frame
	}
	contentHeight := max(height-rows, 0)
	drawMessage(frame.Sub(grid.Area(0, contentHeight, width, rows)).View, err.Error(), look.Danger, look.Ellipsis)
	return frame.Sub(grid.Area(0, 0, width, contentHeight))
}

// drawMessage puts a message with line breaks on one row.
func drawMessage(view grid.View, message string, style grid.Style, ellipsis string) {
	width, _ := view.Size()
	text.Of(strings.ReplaceAll(message, "\n", "; "), style).Truncate(width, ellipsis).Draw(view, 0, 0)
}
