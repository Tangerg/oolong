package base

import (
	"errors"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

// requestFeedback is what became of the latest request a reader made with a key or a
// click. A callback may start a newer request before returning, and must not replace
// that one's outcome when it finishes.
type requestFeedback struct {
	turn *byte
	err  error
}

func (f *requestFeedback) begin() *byte {
	f.turn = new(byte)
	return f.turn
}

func (f *requestFeedback) finish(turn *byte, err error) bool {
	if turn != f.turn {
		return false
	}
	changed := f.err != nil || err != nil
	f.err = err
	return changed
}

// run performs a request and keeps what went wrong until the next one. It reports
// whether the request's owner took it. An owner declines with [scene.ErrUnavailable]
// and no effect, which says nothing about the request this one may have been made
// inside, so that one keeps its turn.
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

// settle replaces whatever is known with the outcome of something that is not a
// request, such as a search. Nil clears it.
func (f *requestFeedback) settle(err error) {
	f.begin()
	f.err = err
}

// An invalid flag alone cannot tell a user or assistive client how to recover.
// Error details are read from their owner, never retained as a second UI value.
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

// Feedback has its own row so text and list hit testing cannot treat an error
// message as editable content. Semantics retain the full message when it clips.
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

// drawMessage fits a message of any number of lines on one row.
func drawMessage(view grid.View, message string, style grid.Style, ellipsis string) {
	width, _ := view.Size()
	text.Of(strings.ReplaceAll(message, "\n", "; "), style).Truncate(width, ellipsis).Draw(view, 0, 0)
}
