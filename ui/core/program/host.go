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

// Host is where a program's input comes from and its frames go.
//
// A program opens the real terminal unless it is given one of these. Being able to
// supply it is what lets an interface be driven and inspected in a test, with no
// terminal in sight.
//
// Everything beyond transport is optional. Each independently useful operation is
// represented by a small consumer interface such as [GroundHost], [CopyHost] or
// [NotifyHost], so implementing one never silently depends on implementing its
// neighbours. [ImageHost] is the exception because its transport and geometry form
// one protocol. Absent capabilities receive harmless defaults.
type Host interface {
	Input() input.Source
	Writer() term.FrameSink
	// Size is the terminal's size in cells. The result must satisfy [grid.ValidateTerminalSize].
	Size() (w, h int, err error)
}

type GroundHost interface{ Ground() grid.Ground }

type ColorHost interface{ Color() grid.Depth }

type WheelHost interface{ Wheel() input.Wheel }

type KeyboardHost interface {
	Keyboard() (input.KeyboardFeatures, bool)
}

type LocaleHost interface{ Locale() string }

type DirectoryHost interface {
	ReportDirectory(path string) error
}

type CopyHost interface{ Copy(text string) error }

// ClipboardReader returns a solicited result to its caller, never through Events.
// ReadClipboard may block and must return when ctx is cancelled. It is invoked on
// a worker; terminal input and the UI owner must remain free to deliver the answer.
type ClipboardReader interface {
	ReadClipboard(ctx context.Context) (string, error)
}

// HandoverHost owns the complete display handover. It first claims exclusive
// ownership, then calls prepare while the interface still has its normal modes,
// and finally gives the display to run. A refused claim or failed prepare must not
// call run. A nil prepare needs no preparation; a nil run is a no-op. The claim
// lasts through restoration, including callback panics, so nested or concurrent
// calls cannot prepare or restore another child's display.
type HandoverHost interface {
	Hand(prepare, run func() error) error
}

type TitleHost interface{ SetTitle(title string) error }

// ProgressHost receives known states from [Session.SetProgress]; rejected states
// never reach the host.
type ProgressHost interface {
	SetProgress(progress term.Progress) error
}

type BellHost interface{ Bell() error }

type NotifyHost interface{ Notify(text string) error }

// ImageHost transmits images and reports the protocol and cell geometry for placement.
// Transmit waits for a confirmed resource. ReleaseImage ends its lifetime and removes
// its placements. NativeTarget identifies the same stable destination as both operations.
// Workers can call these methods concurrently.
type ImageHost interface {
	NativeTarget() grid.NativeTarget
	Graphics() graphics.Protocol
	CellSize() (image.Point, bool)
	Transmit(ctx context.Context, png []byte) (graphics.Resource, error)
	ReleaseImage(img graphics.Resource) error
}

// hostServices is the resolved set of optional host capabilities. It owns the
// fallback semantics, so the event loop invokes ordinary methods and never repeats
// type assertions or spreads nil checks through its state machine.
type hostServices struct {
	groundHost      GroundHost
	colorHost       ColorHost
	wheelHost       WheelHost
	keyboardHost    KeyboardHost
	localeHost      LocaleHost
	directory       DirectoryHost
	copyHost        CopyHost
	clipboardReader ClipboardReader
	handover        HandoverHost
	titleHost       TitleHost
	progressHost    ProgressHost
	bellHost        BellHost
	notifyHost      NotifyHost
	images          ImageHost
}

func hostServicesFor(host Host) hostServices {
	services := hostServices{}
	services.groundHost, _ = host.(GroundHost)
	services.colorHost, _ = host.(ColorHost)
	services.wheelHost, _ = host.(WheelHost)
	services.keyboardHost, _ = host.(KeyboardHost)
	services.localeHost, _ = host.(LocaleHost)
	services.directory, _ = host.(DirectoryHost)
	services.copyHost, _ = host.(CopyHost)
	services.clipboardReader, _ = host.(ClipboardReader)
	services.handover, _ = host.(HandoverHost)
	services.titleHost, _ = host.(TitleHost)
	services.progressHost, _ = host.(ProgressHost)
	services.bellHost, _ = host.(BellHost)
	services.notifyHost, _ = host.(NotifyHost)
	services.images, _ = host.(ImageHost)
	return services
}

func (s hostServices) ground() grid.Ground {
	if s.groundHost == nil {
		return grid.Ground{}
	}
	return s.groundHost.Ground()
}

func (s hostServices) color() grid.Depth {
	if s.colorHost == nil {
		return grid.NoColor
	}
	return s.colorHost.Color()
}

func (s hostServices) wheel() input.Wheel {
	if s.wheelHost == nil {
		return input.Wheel{}
	}
	return s.wheelHost.Wheel()
}

func (s hostServices) keyboard() known.Value[input.KeyboardFeatures] {
	if s.keyboardHost == nil {
		return known.Value[input.KeyboardFeatures]{}
	}
	if features, ok := s.keyboardHost.Keyboard(); ok {
		return known.Of(features)
	}
	return known.Value[input.KeyboardFeatures]{}
}

func (s hostServices) locale() string {
	if s.localeHost == nil {
		return ""
	}
	return s.localeHost.Locale()
}

func (s hostServices) reportDirectory(path string) error {
	if s.directory == nil {
		return nil
	}
	return s.directory.ReportDirectory(path)
}

func (s hostServices) copy(text string) error {
	if s.copyHost == nil {
		return errors.ErrUnsupported
	}
	return s.copyHost.Copy(text)
}

func (s hostServices) setTitle(title string) error {
	if s.titleHost == nil {
		return errors.ErrUnsupported
	}
	return s.titleHost.SetTitle(title)
}

func (s hostServices) setProgress(progress term.Progress) error {
	if s.progressHost == nil {
		return errors.ErrUnsupported
	}
	return s.progressHost.SetProgress(progress)
}

func (s hostServices) bell() error {
	if s.bellHost == nil {
		return errors.ErrUnsupported
	}
	return s.bellHost.Bell()
}

func (s hostServices) notify(text string) error {
	if s.notifyHost == nil {
		return errors.ErrUnsupported
	}
	return s.notifyHost.Notify(text)
}

func (s hostServices) graphics() graphics.Protocol {
	if s.images == nil {
		return graphics.None
	}
	return s.images.Graphics()
}

func (s hostServices) cellSize() (image.Point, bool) {
	if s.images == nil {
		return image.Point{}, false
	}
	return s.images.CellSize()
}

func (s hostServices) transmit(ctx context.Context, png []byte) (graphics.Resource, error) {
	if s.images == nil {
		return graphics.Resource{}, errors.ErrUnsupported
	}
	return s.images.Transmit(ctx, png)
}

func (s hostServices) releaseImage(img graphics.Resource) error {
	if s.images == nil {
		return errors.ErrUnsupported
	}
	return s.images.ReleaseImage(img)
}
