package term

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/link"
)

var (
	titleSet   = ansi.OSCPrefix(ansi.OSCTitle)
	notifySend = ansi.OSCPrefix(ansi.OSCNotify)
)

const commandEnd = string(rune(ansi.Bell))

type title struct {
	mu sync.Mutex
	// set is the last accepted title command. While it is not empty, the saved title
	// still has to be restored.
	set string
}

func (t *title) to(s string, modeBytes int, queue func([]byte) (uint64, error)) error {
	set := titleCommand(s)
	// After a handover the title is sent again in one control frame with the modes.
	if len(set) > controlByteLimit-modeBytes-len(ansi.PushTitle) {
		return ErrPayloadTooLarge
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	out := set
	if t.set == "" {
		out = ansi.PushTitle + set
	}
	if _, err := queue([]byte(out)); err != nil {
		return err
	}
	t.set = set
	return nil
}

func (t *title) enter() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.set == "" {
		return ""
	}
	return ansi.PushTitle + t.set
}

func (t *title) leave() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.set == "" {
		return ""
	}
	return ansi.PopTitle
}

func titleCommand(text string) string { return titleSet + printable(text) + commandEnd }

func notification(text string) string {
	body := printable(text)
	// ConEmu reads OSC 9 text that starts with a digit as a command.
	if !ansi.OSC9Notification(body) {
		body = "• " + body
	}
	return notifySend + body + commandEnd
}

// printable drops control characters: ESC or BEL would end the OSC early and turn
// the rest into commands.
func printable(s string) string {
	return strings.Map(dropControl, strings.ToValidUTF8(s, string(utf8.RuneError)))
}

func dropControl(r rune) rune {
	if unicode.IsControl(r) {
		return -1
	}
	return r
}

// ReportDirectory tells the terminal the current directory, so that it can resolve
// relative paths in the output. An empty path means the process's working directory.
// A path that has no file URI, such as a Windows device path, returns
// [errors.ErrUnsupported]. A nil error means that the report is queued.
func (t *Terminal) ReportDirectory(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("term: report the directory: %w", err)
	}
	host, _ := os.Hostname()
	location, err := link.FileURI(host, filepath.FromSlash(abs))
	if err != nil {
		return fmt.Errorf("term: file URI for %q: %w", abs, err)
	}
	_, err = t.writer.Queue([]byte(ansi.OSCPrefix(ansi.OSCDirectory) + location + ansi.ST))
	return err
}

// SetTitle sets the window title. The end of the session brings the old one back if
// the terminal keeps a title stack. A title that is too long to be sent again after a
// handover returns [ErrPayloadTooLarge].
func (t *Terminal) SetTitle(s string) error {
	return t.title.to(s, len(t.modes.Enter()), t.writer.Queue)
}

func (t *Terminal) Bell() error { _, err := t.writer.Queue([]byte{ansi.Bell}); return err }

// Notify asks for a desktop notification, which a terminal may ignore. Text that
// starts with a digit gets a bullet in front, because ConEmu would run it as a
// command.
func (t *Terminal) Notify(text string) error {
	_, err := t.writer.Queue([]byte(notification(text)))
	return err
}
