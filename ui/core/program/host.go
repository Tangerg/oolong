package program

import (
	"context"
	"image"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/term"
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
