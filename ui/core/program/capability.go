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

// Environment is what was learned about the terminal before the program ran. The zero
// value says that nothing was.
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

// batched sets the batching the host reported, in place of whatever a source put there.
func (e Environment) batched(mouse input.Mouse) input.Mouse {
	if mouse.Action == input.WheelUp || mouse.Action == input.WheelDown {
		mouse.Wheel = e.learned().wheel
	}
	return mouse
}

func (e Environment) Keyboard() (input.KeyboardFeatures, bool) { return e.learned().keyboard.Get() }

// Locale is the locale of the user's terminal. When it is empty, that locale is unknown and
// not the one of this process.
func (e Environment) Locale() string { return e.learned().locale }

// Clipboard is the clipboard of the user's terminal. A host without one fails with
// [errors.ErrUnsupported]. The zero value fails with [ErrStopped], as does any Clipboard
// after its program ended.
type Clipboard struct{ runtime *Runtime }

// Copy queues text for the clipboard. A terminal may refuse it without saying so.
func (c Clipboard) Copy(text string) error {
	host, err := c.runtime.capability[CopyHost]()
	if err != nil {
		return err
	}
	return host.Copy(text)
}

// Read starts reading the clipboard and calls receive once, on the UI goroutine, with the
// result. The end of ctx or of the program revokes that call. An error from Read means that
// nothing was started.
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

// Session controls the terminal around the rendered frames. What the host cannot do fails
// with [errors.ErrUnsupported], except for a directory report, which is ignored. The zero
// value fails with [ErrStopped], as does any Session after its program ended.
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

// Hand gives the display to run and repaints after it returns.
//
// It fails without calling run: with [ErrFrameTimeout] if pending frames cannot be written,
// with [ErrDisplayFailed] once a frame or the transport has failed, with [ErrStopped] once
// the program has ended, and with [errors.ErrUnsupported] if the host is not a
// [HandoverHost].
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
		// The last frame is drawn inside the host's claim. Outside of it, a refused nested
		// handover would draw over the child that has the display.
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
		// A builder can hand over before there is a root.
		if p.root != nil {
			p.root.InvalidateGeometry()
		}
		return nil
	}, run)
}

// Suspend stops this process as job control does, with the terminal released first.
func (s Session) Suspend() error { return s.Hand(term.Suspend) }

func (s Session) SetTitle(title string) error {
	host, err := s.runtime.capability[TitleHost]()
	if err != nil {
		return err
	}
	return host.SetTitle(title)
}

// SetProgress shows progress outside the cell grid, where the terminal can. The zero value
// clears it. An unknown state fails with [term.ErrInvalidProgressState].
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

// Images transmits images to the host. The zero value has no protocol and fails with
// [ErrStopped], as does any Images after its program ended.
//
// Its methods may run on any goroutine. Transmit waits for the terminal, so call it on a
// worker.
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

// Release ends the lifetime of img. Remove its placements first.
func (i Images) Release(img graphics.Resource) error {
	host, err := i.runtime.capability[ImageHost]()
	if err != nil {
		return err
	}
	return host.ReleaseImage(img)
}
