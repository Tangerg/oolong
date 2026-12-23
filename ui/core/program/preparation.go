package program

import "errors"

var errFrameNotReady = errors.New("program: frame preparation is pending")

// ErrRepaintBackpressure ends a repaint that would block input. No frame was drawn, and
// the session goes on.
var ErrRepaintBackpressure = errors.New("program: repaint preparation blocks input")

// Size stays valid through the last frame and is zero after the session.
func (r *Runtime) Size() (width, height int) {
	if r.p != nil && r.p.canvas() != nil {
		return r.p.canvas().Size()
	}
	return 0, 0
}

// SetFramePreparation sets the check that runs before each frame, or removes it if nil.
// The check runs on the UI goroutine. It may start background work, but must not block or
// render.
//
// While it reports false the frame is held back. Nothing polls it, so a task delivery or
// [Runtime.Refresh] must bring the frame back. An error ends the session.
//
// At the end of a session workers are already canceled. A model that is not prepared then
// is not painted: accepted publications replace the old block, or it stays if there are
// none.
func (r *Runtime) SetFramePreparation(prepare func(width, height int) (bool, error)) error {
	p := r.owner()
	if p == nil {
		return ErrStopped
	}
	p.framePreparation = prepare
	r.Refresh()
	return nil
}

func (p *program) frameReady() (bool, error) {
	if p.framePreparation == nil {
		return true, nil
	}
	if p.preparingFrame {
		panic("program: frame preparation is not reentrant")
	}
	p.preparingFrame = true
	defer func() { p.preparingFrame = false }()
	width, height := p.canvas().Size()
	ready, err := p.framePreparation(width, height)
	if err != nil {
		p.frameFailed = true
	}
	return ready, err
}

type repaintRequest struct{ reply func(int, int, error) }

func (p *program) completeRepaint(err error) {
	request := p.pendingRepaint
	if request == nil {
		return
	}
	p.pendingRepaint = nil
	var width, height int
	if err == nil {
		width, height = p.canvas().Size()
	}
	if request.reply != nil {
		completed := false
		defer func() {
			if !completed {
				p.frameFailed = true
			}
		}()
		p.apply(func() bool {
			request.reply(width, height, err)
			return false
		})
		completed = true
	}
}

func (p *program) attemptRepaint() error {
	err := ErrInvocationAborted
	defer func() {
		if !p.frameFailed && errors.Is(err, errFrameNotReady) {
			return
		}
		if err != nil {
			p.frameFailed = true
		}
		p.completeRepaint(err)
	}()
	err = p.repaint()
	if !p.frameFailed && errors.Is(err, errFrameNotReady) {
		return nil
	}
	return err
}
