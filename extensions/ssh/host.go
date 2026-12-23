package ssh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/Tangerg/oolong/ui/core/clipboard"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/term"
)

// Host is a [program.Host] for an SSH session. It learns from the client's environment what
// the terminal can do. A Host must not be copied after first use.
type Host struct {
	source *eventSource
	writer *term.Writer
	modes  term.Modes
	clip   *clipboard.Channel
	locale string
	color  grid.Depth
	wheel  input.Wheel

	windows *windowFeed

	closeOnce sync.Once
	closeErr  error
}

var (
	_ program.Host            = (*Host)(nil)
	_ program.ColorHost       = (*Host)(nil)
	_ program.LocaleHost      = (*Host)(nil)
	_ program.WheelHost       = (*Host)(nil)
	_ program.CopyHost        = (*Host)(nil)
	_ program.ClipboardReader = (*Host)(nil)
)

// start sets the modes before it reads any input. If it fails, there is nothing to reset.
func (h *Host) start(ctx context.Context, channel io.ReadWriter) error {
	h.writer = term.NewWriter(term.WriterConfig{Destination: channel})
	if _, err := h.writer.QueueControl([]byte(h.modes.Enter())); err != nil {
		return errors.Join(fmt.Errorf("ssh: enter terminal modes: %w", err), h.writer.Close())
	}
	h.source = newEventSource(ctx, channel, h.windows, h.clip)
	return nil
}

func (h *Host) Input() input.Source { return h.source }

// Writer returns the queue that also carries the modes, so that [Host.Close] cannot
// overtake a frame.
func (h *Host) Writer() term.FrameSink { return h.writer.Frames() }

func (h *Host) Locale() string { return h.locale }

func (h *Host) Color() grid.Depth { return h.color }

func (h *Host) Wheel() input.Wheel { return h.wheel }

// Copy writes to the clipboard of the user's terminal and not to that of the server.
func (h *Host) Copy(text string) error {
	sequence, err := h.clip.Copy(clipboard.System, text)
	if err != nil {
		return err
	}
	_, err = h.writer.Queue([]byte(sequence))
	return err
}

// ReadClipboard asks the user's terminal. A later read does not take the answer to a
// canceled one.
func (h *Host) ReadClipboard(ctx context.Context) (string, error) {
	return h.clip.Read(ctx, clipboard.System, func(sequence string) error {
		_, err := h.writer.Queue([]byte(sequence))
		return err
	})
}

func (h *Host) Size() (width, height int, _ error) {
	size := h.windows.size()
	return size.Width, size.Height, nil
}

// Close stops the input and resets the modes after the last frame. It leaves the channel
// open, so that the handler can send an exit status. A pending read of the channel ends
// only with the channel.
func (h *Host) Close() error {
	h.closeOnce.Do(func() {
		h.source.close()
		h.writer.CloseAdmission()
		h.clip.Interrupt()
		if err := h.writer.CloseWithFrame(h.modes.Leave()); err != nil {
			h.closeErr = fmt.Errorf("ssh: close frame writer: %w", err)
		}
	})
	return h.closeErr
}
