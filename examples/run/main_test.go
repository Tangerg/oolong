package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/examples/internal/drawn"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/uitest"
)

// observedHost adds exactly the session capabilities this example exercises.
type observedHost struct {
	*uitest.Host
	title    string
	rang     int
	notified int
}

var (
	_ program.TitleHost  = (*observedHost)(nil)
	_ program.BellHost   = (*observedHost)(nil)
	_ program.NotifyHost = (*observedHost)(nil)
)

func (h *observedHost) SetTitle(title string) error {
	h.title = title
	return nil
}

func (h *observedHost) Bell() error {
	h.rang++
	return nil
}

func (h *observedHost) Notify(string) error {
	h.notified++
	return nil
}

func (h *observedHost) leaveAndCheckAttention(t *testing.T, session *uitest.Run) {
	t.Helper()
	h.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	session.Wait()
	if h.title != "" || h.rang != 1 || h.notified != 1 {
		t.Fatalf("command left title %q, rang %d times and sent %d notifications", h.title, h.rang, h.notified)
	}
}

func TestOutputKeepsItsColoursAndFinishedLinesBelongToTheTerminal(t *testing.T) {
	host := &observedHost{Host: uitest.New(t, uitest.Config{Width: 60, Height: 8})}
	var r *runner
	ready := make(chan struct{})
	app := program.InlineConfig{
		Host: host,
		// The depth is named rather than detected: a host that reports no colour
		// makes the assertion below unfalsifiable, which is how the colour claim
		// came to be written as "or the word red".
		Color: grid.TrueColor, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
			// Not newRunner: that one starts a process, and what is being tested is
			// what happens to what it says.
			r = &runner{
				keys:    runnerKeys(),
				out:     new(text.Decoder),
				runtime: runtime,
				command: []string{"a", "command"},
			}
			r.element = drawn.Element("run", r)
			close(ready)
			return r.Element(), nil
		},
	}
	session := uitest.Start(t, app.Run)
	uitest.Await(session, "runner construction", ready)
	host.Shows(t, "ctrl+e: editor")

	// A chunk boundary can fall anywhere, including inside an escape sequence.
	pump := r.pump(nil)
	if err := pump.deliver(t.Context(), func() ([]text.Line, error) { return pump.feed("plain \x1b[3") }); err != nil {
		t.Fatal(err)
	}
	if err := pump.deliver(t.Context(), func() ([]text.Line, error) { return pump.feed("1mred\x1b[0m and more\nsecond line\nhalf a li") }); err != nil {
		t.Fatal(err)
	}

	// What a newline finished is printed into the terminal's own output; what is left
	// is still being drawn.
	host.Until(t, "the terminal to receive the finished lines", func() bool {
		return strings.Contains(host.Frames(), "second line")
	})
	host.Shows(t, "half a li")

	// And the colour survived the chunk boundary: red is 31, and the frame still
	// says 31, so the terminal's own theme decides what red looks like.
	host.Until(t, "the output to keep its colour", func() bool {
		return strings.Contains(host.Frames(), ";31m")
	})

	if err := pump.deliver(t.Context(), pump.flush); err != nil {
		t.Fatal(err)
	}
	if err := r.runtime.Dispatcher().Invoke(t.Context(), func() error { r.finish(nil); return nil }); err != nil {
		t.Fatal(err)
	}
	host.Send(input.Key{Code: input.Character, Rune: 'e', Mods: input.Ctrl})
	host.Shows(t, errors.ErrUnsupported.Error())
	host.Shows(t, "done   ctrl+c: leave")
	host.leaveAndCheckAttention(t, session)
}

func TestCommandBurstHonorsPublicationCapacity(t *testing.T) {
	if len(os.Args) > 1 && os.Args[len(os.Args)-1] == "burst-fixture" {
		fmt.Print("burst-first\nburst-middle\nburst-last")
		os.Exit(0)
	}
	host := &observedHost{Host: uitest.New(t, uitest.Config{Width: 60, Height: 6})}
	app := program.InlineConfig{
		Host: host, Publication: publication.Limits{MaxItems: 1},
		Build: func(rt *program.InlineRuntime) (scene.Element, error) {
			runner, err := newRunner(rt, []string{os.Args[0], "-test.run=^TestCommandBurstHonorsPublicationCapacity$", "--", "burst-fixture"}, text.DecoderConfig{})
			if err != nil {
				return scene.Element{}, err
			}
			return runner.Element(), nil
		},
	}
	session := uitest.Start(t, app.Run)
	host.Shows(t, "done   ctrl+c: leave")
	for _, line := range []string{"burst-first", "burst-middle", "burst-last"} {
		if !strings.Contains(host.Frames(), line) {
			t.Errorf("command completed without publishing %q", line)
		}
	}
	host.leaveAndCheckAttention(t, session)
}
