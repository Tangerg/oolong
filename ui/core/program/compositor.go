package program

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
)

// canvas is where frames go: a screen of the program's own, or a block in the terminal's
// output.
type canvas interface {
	Size() (w, h int)
	Resize(w, h int)
	Invalidate()
	SetDepth(d grid.Depth)
	SetGround(g grid.Ground)
	Frame() grid.View
}

func (p *program) canvas() canvas {
	switch {
	case p.inline != nil:
		return p.inline
	case p.screen != nil:
		return p.screen
	default:
		return nil
	}
}

// drainWriter waits for the pending frames. After a timeout the rest may be drained later.
func (p *program) drainWriter() error {
	waitErr, writeErr := p.waitWriter()
	if writeErr != nil {
		p.failOutput(writeErr)
	}
	if waitErr != nil {
		return errors.Join(waitErr, writeErr)
	}
	return writeErr
}

// What was written counts even if waiting for it failed.
func (p *program) waitWriter() (waitErr, writeErr error) {
	waitErr = p.writer.Drain(term.DrainGrace)
	writeErr = p.observeWriter()
	if waitErr != nil {
		waitErr = errors.Join(ErrFrameTimeout, waitErr)
	}
	return waitErr, writeErr
}

func (p *program) observeWriter() error {
	err := p.writer.Err()
	p.wrote(p.writer.Written())
	return err
}

func (p *program) draw() error {
	_, err := p.present.Present(time.Now(), p.compose)
	return err
}

func (p *program) compose(full bool) (uint64, error) {
	ready, prepareErr := p.frameReady()
	if prepareErr != nil {
		return 0, fmt.Errorf("program: prepare frame: %w", prepareErr)
	}
	if !ready {
		return 0, errFrameNotReady
	}
	if full {
		p.canvas().Invalidate()
	}
	prepared, err := p.root.Prepare(p.canvas().Frame())
	if err != nil {
		return 0, err
	}
	defer prepared.Abort()
	var output grid.Output
	var batch publication.Batch
	if p.inline != nil {
		batch = p.inline.publisher.Prepare()
		output, err = p.inline.Prepare(batch.Contents()...)
	} else {
		output, err = p.screen.Prepare()
	}
	if err != nil {
		return 0, fmt.Errorf("program: construct frame: %w", err)
	}
	return p.commitOutput(output, prepared, batch)
}

// The terminal baseline, the scene geometry and the publications advance together. Output
// of a cleanup has no scene and no publications.
func (p *program) commitOutput(output grid.Output, frame *scene.Prepared, batch publication.Batch) (uint64, error) {
	defer output.Abort()
	var seq uint64
	if payload := output.TakeBytes(); len(payload) > 0 {
		var err error
		seq, err = p.queue(payload, batch)
		if err != nil {
			return 0, err
		}
	}
	output.Commit()
	if frame != nil {
		frame.Commit(seq)
	}
	if batch.Len() > 0 {
		p.inline.publisher.Commit(batch, seq)
	}
	p.wrote(p.writer.Written())
	return seq, nil
}

func (p *program) wrote(sequence uint64) {
	p.present.Wrote(sequence)
	if p.root != nil {
		p.root.Wrote(sequence)
	}
	if p.inline != nil {
		p.inline.publisher.Written(sequence)
	}
}

// After a transport failure the position in the terminal is unknown, so nothing more is
// queued.
func (p *program) queue(frame []byte, batch publication.Batch) (uint64, error) {
	if p.outputFailed {
		return 0, ErrDisplayFailed
	}
	// An external writer can panic after it wrote. Then neither the batch nor the display is
	// safe to write again.
	uncertain := errAdmissionInterrupted
	defer func() {
		if uncertain != nil {
			p.outputFailed = true
			if p.inline != nil {
				p.inline.publisher.FailAdmission(batch, uncertain)
			}
		}
	}()
	seq, err := p.writer.Queue(frame)
	if err == nil && seq <= p.queued || err != nil && seq != 0 {
		violation := fmt.Errorf("%w: got %d after %d", ErrInvalidFrameSequence, seq, p.queued)
		uncertain = term.JoinDelivery(errors.Join(violation, err), p.observeWriter())
		return 0, uncertain
	}
	uncertain = nil
	if err != nil {
		fatal := p.observeWriter()
		err = term.JoinDelivery(err, fatal)
		if fatal != nil || !errors.Is(err, term.ErrQueueFull) {
			p.failOutput(err)
		}
		return 0, err
	}
	p.queued = seq
	return seq, nil
}

// finish settles what the program leaves behind. An inline block is drawn a last time with
// the cursor below it, or the shell's prompt would land on it, and content that was
// published but not written goes with it. A screen takes its content along.
//
// Both wait for the writer, or the last frame could land in what the caller prints next.
func (p *program) finish(result error) error {
	var err error
	if p.inline != nil && !p.outputFailed && p.writer.Err() == nil {
		err = p.leaveBlock()
	}
	waitErr, writeErr := p.waitWriter()
	if p.inline != nil {
		if failure := term.JoinDelivery(errors.Join(err, waitErr), writeErr); failure != nil {
			p.closePublications(failure)
		}
	}
	if waitErr == nil {
		p.flushNotifications()
	}
	return term.JoinDelivery(errors.Join(result, err, waitErr), writeErr)
}

// leaveBlock draws the interface a last time and leaves the cursor below it, for the end
// of a session and for a handover. The next frame begins wherever the cursor is then.
//
// A frame that already failed is not built again: that would run the painters a second
// time to the same failure, while the block on display still needs its cursor moved.
func (p *program) leaveBlock() error {
	var err error
	if !p.frameFailed {
		err = p.renderBlock()
	}
	if p.outputFailed {
		return err
	}
	if errors.Is(err, errFrameNotReady) {
		return p.finishPreparedOutput()
	}
	return errors.Join(err, p.finishBlock())
}

// The model may have moved content of the old block into a publication, and leaving the
// block would show it twice. Accepted publications therefore replace the block without
// painting the unprepared model. Without any, the block stays.
func (p *program) finishPreparedOutput() error {
	batch := p.inline.publisher.Prepare()
	if batch.Len() == 0 {
		return p.finishBlock()
	}
	if err := p.drainWriter(); err != nil {
		return err
	}
	p.inline.Frame()
	output, err := p.inline.Prepare(batch.Contents()...)
	if err != nil {
		return err
	}
	if _, err := p.commitOutput(output, nil, batch); err != nil {
		return err
	}
	return p.finishBlock()
}

func (p *program) renderBlock() error {
	// The previous frame must have left the writer.
	if err := p.drainWriter(); err != nil {
		return err
	}
	_, err := p.compose(false)
	if err != nil && !errors.Is(err, errFrameNotReady) {
		p.frameFailed = true
	}
	return err
}

func (p *program) finishBlock() error {
	// The last live frame can fill the writer, and restoring the cursor must not be lost to
	// that.
	if err := p.drainWriter(); err != nil {
		return err
	}
	output, err := p.inline.PrepareFinish()
	if err != nil {
		return fmt.Errorf("program: finish inline block: %w", err)
	}
	_, err = p.commitOutput(output, nil, publication.Batch{})
	return err
}

func (p *program) repaint() error {
	if err := p.takeFailure(); err != nil {
		return err
	}
	if err := p.drainWriter(); err != nil {
		return err
	}
	p.present.RequestFull()
	if err := p.draw(); err != nil {
		return err
	}
	return p.drainWriter()
}

// RepaintSource is an input source that also asks for complete frames. It must deliver
// the input that came before a request first.
//
// A request receives the size that was drawn, in cells, or zero and an error:
// [ErrRepaintBackpressure] if waiting for the frame would block input, [ErrStopped] if the
// input or the program ended first, and [ErrInvocationAborted] if the repaint panicked. It
// runs on the UI goroutine and must not block. The program can end without taking a
// request, so its sender must watch for the end of Run as well.
type RepaintSource interface {
	Repaints() <-chan func(width, height int, err error)
}

func (p *program) failOutput(err error) {
	p.outputFailed = true
	p.closePublications(err)
}

func (p *program) closePublications(err error) {
	if p.inline != nil {
		p.inline.publisher.Close(err)
	}
}
