package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/uitest"
)

// observedHost adds only the two session capabilities this example exercises.
// Embedding the minimal public test host keeps capability absence testable.
type observedHost struct {
	*uitest.Host
	title    string
	notified []string
}

var (
	_ program.TitleHost  = (*observedHost)(nil)
	_ program.NotifyHost = (*observedHost)(nil)
)

func (h *observedHost) SetTitle(title string) error {
	h.title = title
	return nil
}

func (h *observedHost) Notify(text string) error {
	h.notified = append(h.notified, text)
	return nil
}

func TestWhatIsFinishedIsPrintedAndWhatIsNotIsDrawn(t *testing.T) {
	host := &observedHost{Host: uitest.New(t, uitest.Config{Width: 72, Height: 10})}
	started := make(chan *reader, 1)
	app := program.InlineConfig{Host: host, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
		r, err := newPacedReader(runtime, 64, time.Millisecond)
		if err != nil {
			return scene.Element{}, err
		}
		started <- r
		return r.Element(), nil
	}}
	session := uitest.Start(t, app.Run)

	host.Until(t, "the Markdown heading to become visible", func() bool {
		return strings.Contains(host.Frames(), "What is happening here")
	})
	host.Shows(t, "that is the whole answer")
	if frames := host.Frames(); !strings.Contains(frames, "√") {
		t.Fatal("the streamed display formula was not rendered through the Markdown extension")
	}
	r := uitest.Await(session, "reader construction", started)
	if err := r.runtime.Dispatcher().Invoke(t.Context(), func() error {
		if count := r.view.Controller().Len(); count != 0 {
			t.Errorf("finished answer still has %d interactive items", count)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	session.Wait()
	if host.title != "" || len(host.notified) != 1 || host.notified[0] != "the answer is finished" {
		t.Fatalf("finished with title %q and notifications %q", host.title, host.notified)
	}
}

func TestFinalPreparationFailureDoesNotAnnounceSuccess(t *testing.T) {
	host := &observedHost{Host: uitest.New(t, uitest.Config{Width: 72, Height: 10})}
	app := program.InlineConfig{Host: host, Build: func(rt *program.InlineRuntime) (scene.Element, error) {
		r, err := newPacedReader(rt, 64, time.Hour)
		if err != nil {
			return scene.Element{}, err
		}
		r.render = func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
			return nil, errors.New("renderer unavailable")
		}
		r.finish(nil)
		return r.Element(), nil
	}}
	session := uitest.Start(t, app.Run)
	host.Shows(t, "renderer unavailable")
	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	session.Wait()
	if len(host.notified) != 1 || !strings.Contains(host.notified[0], "renderer unavailable") {
		t.Errorf("want one notification with the final preparation error, got %q", host.notified)
	}
}

func TestWiderViewportCanPublishTheRetainedMarkdown(t *testing.T) {
	host := &observedHost{Host: uitest.New(t, uitest.Config{Width: 60, Height: 10})}
	started := make(chan *reader, 1)
	app := program.InlineConfig{Host: host, Publication: publication.Limits{MaxItemBytes: 1024}, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
		r, err := newPacedReader(runtime, 64, time.Hour)
		if err != nil {
			return scene.Element{}, err
		}
		if err := r.document.Append([]byte(strings.Repeat("x", 600))); err != nil {
			return scene.Element{}, err
		}
		r.finish(nil)
		started <- r
		return r.Element(), nil
	}}
	session := uitest.Start(t, app.Run)
	r := uitest.Await(session, "reader construction", started)
	host.Shows(t, grid.ErrCaptureLimit.Error())
	if !host.Resize(160, 10) {
		t.Fatal("resize refused")
	}
	host.Shows(t, "that is the whole answer")
	if err := r.runtime.Dispatcher().Invoke(t.Context(), func() error {
		if n := r.view.Controller().Len(); n != 0 {
			t.Errorf("wider screen still retains %d blocks, refusal %v", n, r.view.Controller().PublicationError())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl})
	session.Wait()
	if len(host.notified) != 1 || !strings.Contains(host.notified[0], grid.ErrCaptureLimit.Error()) {
		t.Fatalf("completion notifications %q", host.notified)
	}
}
