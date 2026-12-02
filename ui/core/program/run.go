package program

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync"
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

// Run draws the interface until it is asked to stop, its input ends, or the terminal
// fails.
//
// A cancelled context stops the program without being reported as a failure: being
// asked to stop is not one.
func run(ctx context.Context, cfg runConfig) (err error) {
	if validationErr := cfg.Validate(); validationErr != nil {
		return validationErr
	}
	if ctx.Err() != nil {
		return nil
	}
	session, openErr := cfg.openHost()
	if openErr != nil {
		return openErr
	}
	// Giving an owned terminal back matters more than anything that could go wrong
	// while using it: a terminal left in raw mode is one the user has to close.
	defer func() { err = errors.Join(err, session.close()) }()

	p, buildErr := newProgram(ctx, cfg, session.Host)
	if buildErr != nil {
		return buildErr
	}
	defer func() { p.stop(); err = errors.Join(err, p.disposalErr) }()
	return p.run(ctx)
}

// hostSession is a transport and the ownership Run acquired with it. A supplied
// host has nothing to release; a local terminal owns raw mode and must be closed.
type hostSession struct {
	Host
	release func() error
}

func (s hostSession) close() error {
	if s.release == nil {
		return nil
	}
	return s.release()
}

// newProgram binds a validated transport before invoking application code. That
// order keeps malformed hosts from partially constructing an interface and gives a
// component builder only resources that are ready for use.
func newProgram(ctx context.Context, cfg runConfig, host Host) (_ *program, constructionErr error) {
	// The size is asked for once rather than waited for. A program draws before it
	// selects, and a first frame drawn onto a screen of no size is a blank terminal.
	width, height, err := host.Size()
	if err != nil {
		return nil, err
	}
	if err := grid.ValidateTerminalSize(width, height); err != nil {
		return nil, err
	}
	frames := host.Writer()
	if identity.IsNil(frames) {
		return nil, errors.New("program: host returned no frame writer")
	}
	changes := frames.Changes()
	if changes == nil {
		return nil, errors.New("program: frame writer returned no changes channel")
	}
	source := host.Input()
	if identity.IsNil(source) {
		return nil, errors.New("program: host returned no input source")
	}
	events := source.Events()
	if events == nil {
		return nil, errors.New("program: host returned an input source with no event channel")
	}
	p := &program{
		writer:        frames,
		changes:       changes,
		frameInterval: cmp.Or(cfg.FrameInterval, DefaultFrameInterval),
		tasks:         newTaskQueue(cfg.Actions, cfg.Resources),
	}
	services := hostServicesFor(host)
	p.host.Store(&services)
	built := false
	defer func() {
		if !built {
			defer func() { p.stop(); constructionErr = errors.Join(constructionErr, p.disposalErr) }()
			constructionErr = errors.Join(constructionErr, p.takeFailure())
		}
	}()
	sessionContext, cancel := context.WithCancel(ctx)
	p.ctx, p.cancel = sessionContext, cancel
	p.environment = environmentFor(services)
	if err := p.environment.Color().Validate(); err != nil {
		return nil, fmt.Errorf("program: host color: %w", err)
	}
	depth := cfg.Color
	if depth == grid.Auto {
		depth = p.environment.Color()
	}
	if err := p.buildInterface(cfg, width, height, depth); err != nil {
		return nil, err
	}
	p.inputPipe = newInputPipe(sessionContext, p.root, source, events, frames.WrittenAt, cfg.Config)
	built = true
	return p, nil
}

func (p *program) buildInterface(cfg runConfig, width, height int, depth grid.Depth) error {
	var target grid.NativeTarget
	if images := p.host.Load().images; images != nil {
		target = images.NativeTarget()
	}
	if cfg.inline {
		publisher, err := publication.New(publication.Config{Limits: cfg.publication, Width: width, Ground: p.environment.Ground()})
		if err != nil {
			return err
		}
		p.inline = &inlineBlock{Inline: target.Inline(width, height), publisher: publisher}
	} else {
		p.screen = target.Screen(width, height)
	}
	// Construction may publish inline output. Its canvas must already interpret
	// default colours against the same startup facts given to the component.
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

// inlineBlock is an inline session's display: the live block in the terminal's
// own output and the permanent content published above it, which exist together.
type inlineBlock struct {
	*grid.Inline
	publisher *publication.Publisher
}

type program struct {
	environment Environment
	root        *scene.Root
	ctx         context.Context //nolint:containedctx // The runtime owns the session lifetime through final output settlement.
	cancel      context.CancelFunc
	nextTask    uint64
	// A bound host admits runtime operations. Workers may hold the immutable
	// binding through a call while the owner revokes access during shutdown.
	host      atomic.Pointer[hostServices]
	inputPipe *inputPipe
	// Exactly one of screen and inline is set: the interface either has a screen
	// to itself or draws a block in the terminal's own output, which is what
	// printing needs and a screen cannot offer.
	screen *grid.Screen
	inline *inlineBlock
	writer FrameWriter
	// queued is the last sequence this program received. Other users of the same
	// writer may occupy values between frames; only strict forward movement matters.
	queued uint64
	// progress is read once and then owned by the event loop. A writer returning a
	// different channel per call would split one watermark into unrelated streams.
	changes <-chan struct{}

	present          present.Presenter
	frameInterval    time.Duration
	framePreparation func(int, int) (bool, error)
	preparingFrame   bool
	pendingRepaint   *repaintRequest

	// tasks separates finite ordinary action capacity from reserved completion
	// slots. Neither admission path waits for work only this owner can consume.
	tasks       *taskQueue
	disposals   sync.WaitGroup
	disposalMu  sync.Mutex
	disposalErr error

	quit atomic.Bool

	// frameFailed prevents shutdown from invoking a painter that has already failed;
	// outputFailed prevents any further frame from being queued after the transport
	// is known to be unusable. Both belong to the single interface owner.
	frameFailed  bool
	outputFailed bool
	// failure is the first fatal result discovered through an owner-side capability
	// call, which has no return path into the loop of its own. This record and its
	// sole reader, [program.takeFailure], preserve that cause exactly once however
	// the program ends.
	failure error
}

// fail records a fatal result discovered outside the loop's own return path and
// hands err back to the capability's caller. The caller learning of the failure is a
// projection: it may report or recover, but only the record ends the program.
func (p *program) fail(err error) error {
	if p.failure == nil {
		p.failure = err
	}
	return err
}

// takeFailure consumes the recorded failure. The loop takes it on the next turn
// when there is one, and run takes it when Quit or cancellation means there is not.
// Taking clears it, so the two paths cannot report the same failure twice.
func (p *program) takeFailure() error {
	err := p.failure
	p.failure = nil
	return err
}

func (p *program) run(ctx context.Context) (err error) {
	completed := false
	defer func() {
		if !completed {
			p.frameFailed = true
		}
		p.stopWork()
		if p.inline != nil {
			p.inline.publisher.CloseAdmission(ErrStopped)
		}
		defer func() { err = errors.Join(err, p.finish()) }()
		p.completeRepaint(ErrStopped)
		if p.inputPipe != nil {
			// Transport callbacks settle after the loop so their unwind cannot
			// classify an intact model as a failed frame and skip its final paint.
			err = errors.Join(err, p.inputPipe.takeResult())
		}
	}()
	// Taking the record here is what makes its consumption unconditional. A component
	// that stops the program in the same turn it was handed a failure — the ordinary
	// reaction to one — leaves no next turn for draw to take it in.
	err = errors.Join(p.loop(ctx), p.takeFailure())
	completed = true
	return err
}

func (p *program) loop(ctx context.Context) error {
	// due fires when a frame that was turned away for arriving too soon becomes
	// allowed. Without it the last update of a burst would sit undrawn until something
	// else happened to wake the loop.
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
		} else if err := p.draw(); err != nil && (p.frameFailed || !errors.Is(err, term.ErrQueueFull) && !errors.Is(err, errFrameNotReady)) {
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
		// EOF must end a readiness wait without discarding input already
		// admitted behind it. Settle the barrier, then drain the normal queue.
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
		case p.inputPipe.consumed <- item.bytes:
		case <-p.inputPipe.done:
			// EOF can leave buffered input. Its reader has released its budget,
			// so draining the accepted events needs no further credit delivery.
		}
		if item.repaint != nil {
			return false, p.answerRepaint(item.repaint)
		}
		// Input can win the select while a completed modal frame's notification is still pending.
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

// answerRepaint redraws from nothing and tells whoever asked how it went, before the
// loop ends on the same error: a caller waiting on the reply would otherwise learn
// only that the program had stopped.
func (p *program) answerRepaint(request *repaintRequest) error {
	if p.pendingRepaint != nil {
		panic("program: repaint request already pending")
	}
	p.pendingRepaint = request
	return p.attemptRepaint()
}

// runTasks takes one scheduling turn. Work posted while this batch runs leaves
// another wake-up, so a burst already waiting cannot keep input out of the select.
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
	p.wrote(p.writer.Written())
	err := p.writer.Err()
	if err == nil && !open {
		err = fmt.Errorf("program: frame writer changes channel closed: %w", term.ErrClosed)
	}
	if err == nil {
		return nil
	}
	// A terminal that has failed a write does not recover, and an interface that
	// cannot reach its terminal has nothing left to do.
	p.failOutput(err)
	return err
}

func (p *program) apply(task func() bool) {
	before := p.root.Progress().ModelRevision
	invalidate := task()
	// An invalidating task always settles the scene: a revision it advanced may
	// have been only a focus move, which does not settle modal layers itself.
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
		p.canvas().Resize(e.Width, e.Height)
		if p.inline != nil {
			if err := p.inline.publisher.SetGeometry(e.Width, p.environment.Ground()); err != nil {
				return err
			}
		}
		p.root.InvalidateGeometry()
		p.present.RequestFull()
		return nil
	case input.FocusIn:
		// A terminal regaining focus may have been drawn over, so it gets a complete
		// frame; the application still hears about it, as it hears about FocusOut.
		p.root.InvalidateGeometry()
		p.present.RequestFull()
	}
	// Consumption controls propagation, not whether handling changed application state.
	p.root.HandleInput(ev)
	p.present.RequestBy(time.Now(), p.frameInterval)
	return nil
}

func (p *program) stopWork() {
	p.host.Store(nil)
	if p.cancel != nil {
		p.cancel()
	}
	if p.tasks != nil {
		p.tasks.stop()
	}
	p.disposals.Wait()
	if p.inputPipe != nil {
		<-p.inputPipe.done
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

func (p *program) stop() {
	// A retained Runtime still exposes its startup environment. Once cleanup
	// unwinds it must not keep the host, frame buffers or queued input reachable.
	defer func() {
		p.root, p.screen, p.inline = nil, nil, nil
		p.writer, p.changes, p.inputPipe = nil, nil, nil
		p.ctx, p.cancel = nil, nil
		p.framePreparation, p.pendingRepaint = nil, nil
	}()
	p.stopWork()
	if p.inline != nil {
		p.inline.publisher.Close(ErrStopped)
		defer p.flushClosedPublisher()
	}
	if p.root != nil {
		p.root.Close()
	}
}

// There is no later owner turn after stop. A closed publisher cannot register
// more listeners and claims each callback before running it. Unwinding must
// therefore finish only the uncalled suffix, never replay the interrupted call.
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
