package program

import (
	"context"
	"image"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/term"
)

// Host is where a program's input comes from and its frames go. Without one a program opens
// the terminal. Everything beyond transport is an interface of its own that a Host may
// implement, such as [GroundHost], [CopyHost] or [NotifyHost].
type Host interface {
	Input() input.Source
	Writer() term.FrameSink
	// Size is in cells and must satisfy [grid.ValidateTerminalSize].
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

// ClipboardReader reads the clipboard for its caller, never through Events. ReadClipboard
// runs on a worker, may block and must return when ctx is canceled.
type ClipboardReader interface {
	ReadClipboard(ctx context.Context) (string, error)
}

// HandoverHost gives the display away. It claims the display, calls prepare while the
// interface still has its modes, and then calls run. If the claim is refused or prepare
// fails, run is not called. Either function may be nil. The claim lasts until the display
// is restored, also after a panic, so no nested or concurrent call can take it.
type HandoverHost interface {
	Hand(prepare, run func() error) error
}

type TitleHost interface{ SetTitle(title string) error }

// ProgressHost receives only valid states.
type ProgressHost interface {
	SetProgress(progress term.Progress) error
}

type BellHost interface{ Bell() error }

type NotifyHost interface{ Notify(text string) error }

// ImageHost transmits images and knows the protocol and the size of a cell. Transmit waits
// for the terminal to confirm, ReleaseImage removes an image with its placements, and
// NativeTarget is where both go. The methods must be safe for concurrent use.
type ImageHost interface {
	NativeTarget() grid.NativeTarget
	Graphics() graphics.Protocol
	CellSize() (image.Point, bool)
	Transmit(ctx context.Context, png []byte) (graphics.Resource, error)
	ReleaseImage(img graphics.Resource) error
}
