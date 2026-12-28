package program

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/Tangerg/oolong/ui/core/deadline"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/present"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// run draws until it is asked to stop, its input ends or the terminal fails. Being asked to
// stop is not a failure.
func run(ctx context.Context, cfg runConfig) (err error) {
	if ctx.Err() != nil {
		return nil
	}
	if cfg.Host != nil {
		return runOnHost(ctx, cfg, cfg.Host)
	}
	terminal, err := term.Open(term.Config{Features: cfg.Terminal, AltScreen: cfg.publication == nil})
	if err != nil {
		return err
	}
	defer func() { err = terminal.CloseAfter(err) }()
	return runOnHost(ctx, cfg, terminal)
}

func runOnHost(ctx context.Context, cfg runConfig, host Host) (err error) {
	// The first frame is drawn before any event could report the size.
	width, height, err := host.Size()
	if err != nil {
		return err
	}
	if err = grid.ValidateTerminalSize(width, height); err != nil {
		return err
	}
	frames := host.Writer()
	if identity.IsNil(frames) {
		return errors.New("program: host returned no frame writer")
	}
	changes := frames.Changes()
	if changes == nil {
		return errors.New("program: frame writer returned no changes channel")
	}
	source := host.Input()
	if identity.IsNil(source) {
		return errors.New("program: host returned no input source")
	}
	events := source.Events()
	if events == nil {
		return errors.New("program: host returned an input source with no event channel")
	}
	p := &program{
		writer:        frames,
		changes:       changes,
		frameInterval: cmp.Or(cfg.FrameInterval, DefaultFrameInterval),
		tasks:         newTaskQueue(cfg.Actions, cfg.Resources),
	}
	p.host.Store(&host)
	defer func() { err = p.endSession(err) }()
	sessionContext, cancel := context.WithCancel(ctx)
	p.ctx, p.cancel = sessionContext, cancel
	p.environment = environmentFor(host)
	if err = p.environment.Color().Validate(); err != nil {
		return fmt.Errorf("program: host color: %w", err)
	}
	depth := cfg.Color
	if depth == grid.Auto {
		depth = p.environment.Color()
	}
	if err = p.buildInterface(cfg, host, width, height, depth); err != nil {
		return err
	}
	capture := inputCapture{root: p.root, environment: p.environment, writtenAt: frames.WrittenAt}
	p.inputPipe = newInputPipe(sessionContext, capture, source, events, cfg.Config)
	returned := false
	defer func() {
		if !returned {
			p.frameFailed = true
		}
	}()
	err = p.loop(ctx)
	returned = true
	return err
}

func (p *program) buildInterface(cfg runConfig, host Host, width, height int, depth grid.Depth) error {
	var target grid.NativeTarget
	if images, ok := host.(ImageHost); ok {
		target = images.NativeTarget()
	}
	if cfg.publication != nil {
		canvas := target.Inline(width, height)
		publisher, err := publication.New(publication.Config{Limits: *cfg.publication, Viewport: canvas})
		if err != nil {
			return err
		}
		p.inline = &inlineBlock{Inline: canvas, publisher: publisher}
	} else {
		p.screen = target.Screen(width, height)
	}
	// The builder may publish, which already needs the colors of the terminal.
	p.canvas().SetDepth(depth)
	p.canvas().SetGround(p.environment.Ground())
	runtime := &Runtime{p: p}
	element, err := cfg.build(runtime)
	if err != nil {
		return fmt.Errorf("program: build interface: %w", err)
	}
	if element.IsZero() {
		return errors.New("program: builder returned an empty element")
	}
	root, err := scene.NewRoot(scene.RootConfig{Element: element})
	if err != nil {
		return fmt.Errorf("program: attach interface: %w", err)
	}
	p.root = root
	return nil
}

// inlineBlock is the display of an inline session: the live block and the content
// published above it.
type inlineBlock struct {
	*grid.Inline
	publisher *publication.Publisher
}

type program struct {
	environment Environment
	root        *scene.Root
	ctx         context.Context //nolint:containedctx // The runtime owns the session lifetime through final output settlement.
	cancel      context.CancelFunc
	// A worker may hold the immutable binding through a call while shutdown revokes access.
	host      atomic.Pointer[Host]
	inputPipe *inputPipe
	// Exactly one of screen and inline is set.
	screen *grid.Screen
	inline *inlineBlock
	writer term.FrameSink
	// Others can use the same writer, so there may be gaps between sequences.
	queued uint64
	// changes is read once, because a writer may return another channel for every call.
	changes <-chan struct{}

	present          present.Presenter
	frameInterval    time.Duration
	framePreparation func(int, int) (bool, error)
	preparingFrame   bool
	pendingRepaint   *repaintRequest

	tasks *taskQueue

	quit atomic.Bool

	// frameFailed keeps shutdown from running painters that failed, and outputFailed keeps
	// frames from a transport that did.
	frameFailed  bool
	outputFailed bool
	// failure is the first fatal result of an operation that has no way back into the loop.
	failure error
}

// fail records a fatal result and returns it. The caller may react to it, but only the
// record ends the program.
func (p *program) fail(err error) error {
	if p.failure == nil {
		p.failure = err
	}
	return err
}

// takeFailure clears the failure, so that the loop and endSession cannot both report it.
func (p *program) takeFailure() error {
	err := p.failure
	p.failure = nil
	return err
}

func (p *program) loop(ctx context.Context) error {
	// Without a timer the last update of a burst would wait for some other event.
	due := deadline.NewTimer()
	defer due.Stop()

	p.present.RequestFull()
	for !p.quit.Load() {
		p.flushNotifications()
		if err := p.takeFailure(); err != nil {
			p.frameFailed = true
			return err
		}
		if p.pendingRepaint != nil {
			if err := p.attemptRepaint(); err != nil {
				return err
			}
		} else if err := p.draw(); err != nil && (p.frameFailed || p.outputFailed || !errors.Is(err, term.ErrQueueFull) && !errors.Is(err, errFrameNotReady)) {
			p.frameFailed = true
			return err
		}
		p.flushNotifications()
		due.Schedule(p.present.DueAt())
		last, err := p.wait(ctx, due)
		if last || err != nil {
			return err
		}
	}
	return nil
}

func (p *program) wait(ctx context.Context, due *deadline.Timer) (last bool, err error) {
	inputs := p.inputPipe.events
	var inputEnded <-chan struct{}
	var pressure chan chan<- bool
	var blocked chan bool
	if p.pendingRepaint != nil {
		inputs = nil
		inputEnded = p.inputPipe.done
		pressure = p.inputPipe.pressure
		blocked = make(chan bool, 1)
	}
	select {
	case <-ctx.Done():
		return true, nil

	case <-inputEnded:
		// The end of input ends the wait for this frame. Input that was admitted behind the
		// request still counts.
		p.completeRepaint(ErrStopped)
		return false, nil

	case pressure <- blocked:
		if <-blocked {
			p.completeRepaint(ErrRepaintBackpressure)
		}
		return false, nil

	case item, ok := <-inputs:
		if !ok {
			return true, nil
		}
		select {
		case p.inputPipe.consumed <- item.byteSize():
		case <-p.inputPipe.done:
			// The reader has released its budget, so the events that are left need no credit.
		}
		if item.repaint != nil {
			return false, p.answerRepaint(item.repaint)
		}
		// Input can win the select while the notification of a completed frame waits.
		p.wrote(p.writer.Written())
		return false, p.handleInput(item.event)

	case <-p.tasks.wake:
		p.runTasks()
		return false, nil

	case _, ok := <-p.changes:
		return false, p.writerChanged(ok)

	case <-due.Channel():
		return false, nil
	}
}

// answerRepaint replies before the loop ends on the same error, or the caller would learn
// only that the program stopped.
func (p *program) answerRepaint(request *repaintRequest) error {
	if p.pendingRepaint != nil {
		panic("program: repaint request already pending")
	}
	p.pendingRepaint = request
	return p.attemptRepaint()
}

// runTasks runs one turn. Work posted meanwhile waits for another, so a burst cannot keep
// input out.
func (p *program) runTasks() {
	tasks, refresh := p.tasks.take()
	for _, task := range tasks {
		p.apply(task)
		if p.quit.Load() {
			return
		}
	}
	if refresh {
		p.present.RequestBy(time.Now(), p.frameInterval)
	}
}

func (p *program) writerChanged(open bool) error {
	err := p.observeWriter()
	if err == nil && !open {
		err = fmt.Errorf("program: frame writer changes channel closed: %w", term.ErrClosed)
	}
	if err == nil {
		return nil
	}
	// A terminal that failed a write does not recover.
	p.failOutput(err)
	return err
}

func (p *program) apply(task func() bool) {
	before := p.root.Progress().ModelRevision
	invalidate := task()
	// The change may have been only a focus move, which does not settle modal layers.
	if invalidate {
		p.root.Changed()
	} else if p.root.Progress().ModelRevision == before {
		return
	}
	p.present.RequestBy(time.Now(), p.frameInterval)
}

func (p *program) handleInput(ev scene.CapturedInput) error {
	switch e := ev.Input().(type) {
	case input.Resize:
		if err := grid.ValidateTerminalSize(e.Width, e.Height); err != nil {
			return err
		}
		canvas := p.canvas()
		previousWidth, _ := canvas.Size()
		canvas.Resize(e.Width, e.Height)
		if p.inline != nil && e.Width != previousWidth {
			p.inline.publisher.ViewportChanged()
		}
		p.root.InvalidateGeometry()
		p.present.RequestFull()
		return nil
	case input.FocusIn:
		// Something may have been drawn over the terminal while it had no focus.
		p.root.InvalidateGeometry()
		p.present.RequestFull()
	}
	// The result says who used the event, not whether anything changed.
	p.root.HandleInput(ev)
	p.present.RequestBy(time.Now(), p.frameInterval)
	return nil
}

func (p *program) stopWork() {
	p.host.Store(nil)
	if pipe := p.inputPipe; pipe != nil {
		defer func() { <-pipe.done }()
	}
	if p.tasks != nil {
		p.tasks.stop()
		defer p.tasks.disposals.Wait()
	}
	// Unlinking the parent context can run application code that panics, so everything else
	// comes first.
	if p.cancel != nil {
		p.cancel()
	}
}

func (p *program) flushNotifications() {
	before := p.root.Progress().ModelRevision
	p.root.FlushNotifications()
	changed := p.root.Progress().ModelRevision != before
	if p.inline != nil && p.inline.publisher.FlushNotifications() {
		changed = true
	}
	if changed {
		p.present.RequestBy(time.Now(), p.frameInterval)
		p.tasks.requestFrame()
	}
}

// Only a session that ran owes a last frame, which the input pipe tells. Every session must
// settle its workers.
func (p *program) endSession(result error) (err error) {
	err = errors.Join(result, p.takeFailure())
	defer func() { err = p.detach(err) }()
	if p.inputPipe != nil {
		defer func() { err = p.drainSession(err) }()
	}
	p.stopWork()
	return err
}

func (p *program) drainSession(result error) (err error) {
	if p.inline != nil {
		p.inline.publisher.CloseAdmission(ErrStopped)
	}
	err = result
	defer func() { err = p.finish(err) }()
	p.completeRepaint(ErrStopped)
	// A panic of an input callback says nothing about the model, so the last frame is
	// painted first.
	return errors.Join(err, p.inputPipe.takeResult())
}

func (p *program) detach(result error) (err error) {
	err = result
	// A Runtime that is kept must not keep the host, the frames or the queued input.
	defer func() {
		if p.tasks != nil && p.tasks.disposalErr != nil {
			err = errors.Join(err, p.tasks.disposalErr)
			p.tasks.disposalErr = nil
		}
		p.root, p.screen, p.inline = nil, nil, nil
		p.writer, p.changes, p.inputPipe = nil, nil, nil
		p.ctx, p.cancel = nil, nil
		p.framePreparation, p.pendingRepaint = nil, nil
	}()
	if p.inline != nil {
		p.inline.publisher.Close(ErrStopped)
		defer p.flushClosedPublisher()
	}
	if p.root != nil {
		p.root.Close()
	}
	return err
}

// No further turn follows. After a panic the listeners that were not called yet still are,
// and the one that panicked is not called again.
func (p *program) flushClosedPublisher() {
	finished := false
	defer func() {
		if !finished {
			p.flushClosedPublisher()
		}
	}()
	for p.inline.publisher.FlushNotifications() {
	}
	finished = true
}
