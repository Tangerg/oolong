package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/uitest"
)

// observedHost adds only the two session capabilities this example exercises.
// Embedding the minimal public test host keeps capability absence testable.
type observedHost struct {
	*uitest.Host
	mu       sync.Mutex
	title    string
	notified []string
}

func (h *observedHost) SetTitle(title string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.title = title
	return nil
}

func (h *observedHost) Notify(text string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.notified = append(h.notified, text)
	return nil
}

func (h *observedHost) state() (string, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.title, len(h.notified)
}

func TestWhatIsFinishedIsPrintedAndWhatIsNotIsDrawn(t *testing.T) {
	host := &observedHost{Host: uitest.New(t, uitest.Config{Width: 72, Height: 10})}
	started := make(chan *reader, 1)
	done := make(chan error, 1)
	go func() {
		app, err := program.NewInline(program.InlineConfig{Host: host, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
			r, err := newPacedReader(runtime, 64, time.Millisecond)
			if err != nil {
				return scene.Element{}, err
			}
			started <- r
			return r.Element(), nil
		}})
		if err == nil {
			err = app.Run(t.Context())
		}
		done <- err
	}()

	host.Until(t, "the Markdown heading to become visible", func() bool {
		return strings.Contains(host.Frames(), "What is happening here")
	})
	host.Until(t, "the answer to finish", func() bool {
		title, notified := host.state()
		return title == "" && notified == 1
	})
	if frames := host.Frames(); !strings.Contains(frames, "√") {
		t.Fatal("the streamed display formula was not rendered through the Markdown extension")
	}
	host.Shows(t, "that is the whole answer")
	r := <-started
	if err := r.runtime.Dispatcher().Invoke(t.Context(), func() error {
		if count := r.view.Controller().Len(); count != 0 {
			t.Errorf("finished answer still has %d interactive items", count)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	if err := <-done; err != nil {
		t.Fatalf("the program ended with %v", err)
	}
}

func TestFinalPreparationFailureDoesNotAnnounceSuccess(t *testing.T) {
	host := &observedHost{Host: uitest.New(t, uitest.Config{Width: 72, Height: 10})}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		app, err := program.NewInline(program.InlineConfig{Host: host, Build: func(rt *program.InlineRuntime) (scene.Element, error) {
			r, err := newPacedReader(rt, 64, time.Hour)
			if err != nil {
				return scene.Element{}, err
			}
			r.render = func(context.Context, string) (grid.Drawable, error) {
				return nil, errors.New("renderer unavailable")
			}
			r.finish(nil)
			return r.Element(), nil
		}})
		if err == nil {
			err = app.Run(ctx)
		}
		done <- err
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("run: %v", err)
		}
	})
	host.Until(t, "the final outcome to be reported", func() bool {
		_, notified := host.state()
		return notified > 0
	})
	host.mu.Lock()
	message := host.notified[0]
	host.mu.Unlock()
	if !strings.Contains(message, "renderer unavailable") {
		t.Errorf("notification lost final preparation error: %q", message)
	}
	host.Shows(t, "renderer unavailable")
}
