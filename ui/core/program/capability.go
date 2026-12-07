package program

import (
	"context"
	"errors"
	"image"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/known"
)

// Environment is the stable set of terminal facts learned before a program runs.
// Its zero value reports that nothing was learned.
type Environment struct{ facts *environmentFacts }

type environmentFacts struct {
	ground   grid.Ground
	color    grid.Depth
	wheel    input.Wheel
	keyboard known.Value[input.KeyboardFeatures]
	locale   string
}

var unknownEnvironment = environmentFacts{color: grid.NoColor}

func environmentFor(host Host) Environment {
	facts := unknownEnvironment
	if h, ok := host.(GroundHost); ok {
		facts.ground = h.Ground()
	}
	if h, ok := host.(ColorHost); ok {
		facts.color = h.Color()
	}
	if h, ok := host.(WheelHost); ok {
		facts.wheel = h.Wheel()
	}
	if h, ok := host.(KeyboardHost); ok {
		if features, learned := h.Keyboard(); learned {
			facts.keyboard = known.Of(features)
		}
	}
	if h, ok := host.(LocaleHost); ok {
		facts.locale = h.Locale()
	}
	return Environment{facts: &facts}
}

func (e Environment) learned() *environmentFacts {
	if e.facts == nil {
		return &unknownEnvironment
	}
	return e.facts
}

func (e Environment) Ground() grid.Ground { return e.learned().ground }

func (e Environment) Color() grid.Depth { return e.learned().color }

func (e Environment) Wheel() input.Wheel { return e.learned().wheel }

// batched gives a wheel report the batching its host reported, so every view reads
// the same measure from the report instead of each being told it separately. The
// session is the only writer: whatever a source put there is replaced, and a host
// that reported nothing gives the common arrangement.
func (e Environment) batched(mouse input.Mouse) input.Mouse {
	if mouse.Action == input.WheelUp || mouse.Action == input.WheelDown {
		mouse.Wheel = e.learned().wheel
	}
	return mouse
}

func (e Environment) Keyboard() (input.KeyboardFeatures, bool) { return e.learned().keyboard.Get() }

// Locale reports the character locale of the user-facing terminal. An empty string
// means the host made no claim; it does not mean the process locale should be used.
func (e Environment) Locale() string { return e.learned().locale }

// Clipboard is the clipboard associated with the user-facing host. A host without
// one refuses with [errors.ErrUnsupported]; a zero Clipboard, like one whose
// program has ended, refuses with [ErrStopped].
type Clipboard struct{ runtime *Runtime }

// Copy queues text for the host's clipboard. A nil error means it was queued, not
// that the terminal accepted it: terminals may refuse clipboard access silently.
func (c Clipboard) Copy(text string) error {
	host, err := c.runtime.capability[CopyHost]()
	if err != nil {
		return err
	}
	return host.Copy(text)
}

// Read reserves completion capacity before starting a host read. receive runs
// once on this UI owner with the result or failure. Caller cancellation or runtime
// shutdown revokes the callback; ctx communicates cancellation to the caller.
// A returned error means no work was accepted. A nil callback is invalid.
func (c Clipboard) Read(ctx context.Context, receive func(string, error)) error {
	reader, err := c.runtime.capability[ClipboardReader]()
	if err != nil {
		return err
	}
	if receive == nil {
		return errors.New("program: clipboard read requires a receiver")
	}
	scope, err := c.runtime.NewScope(ScopeConfig{Context: ctx}) //nolint:contextcheck // ScopeConfig carries the caller's context into the existing lifetime owner.
	if err != nil {
		return err
	}
	_, err = scope.Start(Work[string]{
		Run: reader.ReadClipboard,
		Apply: func(value string, readErr error) {
			defer scope.Close()
			receive(value, readErr)
		},
	})
	if err != nil {
		scope.Close()
	}
	return err
}

// Session controls the live terminal session around rendered frames. It groups
// operations that must remain ordered with the interface owner's state. A running
// host without a capability returns [errors.ErrUnsupported] for it; directory
// reporting remains optional host metadata and succeeds silently instead. A zero
// Session, like one whose program has ended, returns [ErrStopped].
//
// Like Clipboard and Images, it retains the runtime lifetime, so a copied capability
// cannot continue changing an externally owned host after that program ends.
type Session struct{ runtime *Runtime }

// ReportDirectory tells the host which directory relative links belong to.
func (s Session) ReportDirectory(path string) error {
	host, err := s.runtime.capability[DirectoryHost]()
	if errors.Is(err, errors.ErrUnsupported) {
		return nil
	}
	if err != nil {
		return err
	}
	return host.ReportDirectory(path)
}

// Hand gives exclusive display ownership to run and repaints after it returns. If
// pending frames cannot drain, it returns [ErrFrameTimeout] without calling run.
// It returns [ErrStopped] once the program has ended and [errors.ErrUnsupported]
// for a host that is not a [HandoverHost], in both cases without calling run or
// disturbing the display. Once a frame
// or the transport has failed it returns [ErrDisplayFailed] on the same terms: the
// display cannot be left in a describable state, so it is not given away and the
// failure is not made to happen a second time.
// A nil callback is a no-op.
func (s Session) Hand(run func() error) error {
	if run == nil {
		return nil
	}
	handover, err := s.runtime.capability[HandoverHost]()
	if err != nil {
		return err
	}
	p := s.runtime.p
	if p.frameFailed || p.outputFailed {
		return ErrDisplayFailed
	}
	return handover.Hand(func() error {
		// Preparation belongs inside the host's claim: otherwise a refused nested
		// handover can draw the interface over a child that still owns the display.
		defer p.present.RequestFull()
		if p.inline != nil && p.root != nil {
			if err := p.leaveBlock(); err != nil {
				return p.fail(err)
			}
		}
		if err := p.drainWriter(); err != nil {
			if p.outputFailed {
				return p.fail(err)
			}
			return err
		}
		// A builder can hand over before its root exists and anything was drawn.
		if p.root != nil {
			p.root.InvalidateGeometry()
		}
		return nil
	}, run)
}

// Suspend uses [Session.Hand] so terminal ownership is released before job
// control can stop this process. Hand owns admission and restoration; [term.Suspend]
// preserves the host's signal policy and owns the platform's delivery boundary.
func (s Session) Suspend() error { return s.Hand(term.Suspend) }

func (s Session) SetTitle(title string) error {
	host, err := s.runtime.capability[TitleHost]()
	if err != nil {
		return err
	}
	return host.SetTitle(title)
}

// SetProgress presents task progress outside the cell grid when supported. The
// zero value clears an earlier value. It is independent of progress drawn inside
// the interface, which remains ordinary component state.
// Unknown states return [term.ErrInvalidProgressState] before the host is called.
func (s Session) SetProgress(progress term.Progress) error {
	if err := progress.State.Validate(); err != nil {
		return err
	}
	host, err := s.runtime.capability[ProgressHost]()
	if err != nil {
		return err
	}
	return host.SetProgress(progress)
}

func (s Session) Bell() error {
	host, err := s.runtime.capability[BellHost]()
	if err != nil {
		return err
	}
	return host.Bell()
}

func (s Session) Notify(text string) error {
	host, err := s.runtime.capability[NotifyHost]()
	if err != nil {
		return err
	}
	return host.Notify(text)
}

// Images is the host's image transport. Its zero value, like one whose program has
// ended, reports no protocol and refuses transmission and release with [ErrStopped].
//
// Its methods may run on any goroutine. Transmit waits for terminal confirmation,
// so a worker calls it and delivers the live resource to the UI owner. Each call
// uses the host binding it acquired on entry.
type Images struct{ runtime *Runtime }

func (i Images) Protocol() graphics.Protocol {
	host, err := i.runtime.capability[ImageHost]()
	if err != nil {
		return graphics.None
	}
	return host.Graphics()
}

func (i Images) CellSize() (image.Point, bool) {
	host, err := i.runtime.capability[ImageHost]()
	if err != nil {
		return image.Point{}, false
	}
	return host.CellSize()
}

func (i Images) Transmit(ctx context.Context, png []byte) (graphics.Resource, error) {
	host, err := i.runtime.capability[ImageHost]()
	if err != nil {
		return graphics.Resource{}, err
	}
	return host.Transmit(ctx, png)
}

// Release ends the transmitted image's lifetime. Remove all its placements before
// calling this; the handle must not be placed again without retransmission.
func (i Images) Release(img graphics.Resource) error {
	host, err := i.runtime.capability[ImageHost]()
	if err != nil {
		return err
	}
	return host.ReleaseImage(img)
}
