package preparation_test

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"testing"
	"testing/synctest"
	"weak"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/preparation"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestAFrameWaitsForItsLayoutAndThenCostsNothing(t *testing.T) {
	inSession(t, 0, func(s *session) {
		cold := &body{}
		shown := showing(line("passive"), nil, prepared(screenWidth), cold)
		s.do(func() {
			if s.frame(screenWidth, shown) || shown.retried != 0 {
				t.Error("painted a body without a layout")
			}
		})
		s.do(func() {
			for range 100 {
				if !s.frame(screenWidth, shown) {
					t.Error("a prepared frame waited")
				}
			}
			// The last frame of a session comes after its scopes have ended.
			s.scope.Close()
			if !s.frame(screenWidth, shown) {
				t.Error("a prepared frame needed the scope")
			}
		})
		if !slices.Equal(cold.widths, []int{screenWidth}) || shown.retried != 1 {
			t.Errorf("laid out at %v and retried %d times", cold.widths, shown.retried)
		}
	})
}

func TestOnlyTheLatestFrameIsLaidOut(t *testing.T) {
	inSession(t, 0, func(s *session) {
		held, release := gate(t)
		slow, r := &body{hold: held}, &renderer{}
		added := &body{}
		shown := showing(slow)
		s.do(func() { s.frame(40, shown) })
		s.do(func() {
			s.queue.Prepare(document(t, "waiting", true), r.render)
			s.frame(30, shown)
			s.frame(20, shown)
			// Content that arrives before the worker is free belongs to the same layout.
			shown.show(slow, added)
		})
		release()
		s.do(func() {})
		if !slices.Equal(slow.widths, []int{40, 20}) || !slices.Equal(added.widths, []int{20}) {
			t.Errorf("laid out at %v and %v", slow.widths, added.widths)
		}
		if len(r.sources) != 1 {
			t.Errorf("rendered %q", r.sources)
		}
	})
}

func TestALayoutGoesBeforeAWaitingDocument(t *testing.T) {
	inSession(t, 0, func(s *session) {
		held, release := gate(t)
		r := &renderer{hold: map[string]<-chan struct{}{"running": held, "waiting": held}}
		cold := &body{}
		s.do(func() {
			s.queue.Prepare(document(t, "running", true), r.render)
			s.queue.Prepare(document(t, "waiting", true), func(ctx context.Context, source string, earlier grid.Drawable) (grid.Drawable, error) {
				if len(cold.widths) == 0 {
					t.Error("rendered a document while a frame was waiting")
				}
				return plain(ctx, source, earlier)
			})
			s.frame(screenWidth, showing(cold))
		})
		release()
		s.do(func() {})
		if len(cold.widths) != 1 {
			t.Errorf("laid out at %v", cold.widths)
		}
	})
}

func TestAFrameThatNeedsNothingWithdrawsTheOneBeforeIt(t *testing.T) {
	inSession(t, 0, func(s *session) {
		held, release := gate(t)
		r := &renderer{hold: map[string]<-chan struct{}{"running": held}}
		kept, replaced := prepared(40), &body{}
		other := showing(replaced)
		s.do(func() {
			s.queue.Prepare(document(t, "running", true), r.render)
			if s.frame(20, showing(kept)) || !s.frame(40, showing(kept)) {
				t.Error("a rendering held back a frame that was laid out")
			}
		})
		release()
		s.do(func() {})
		if len(kept.widths) != 0 {
			t.Errorf("laid out at %v after returning to the first width", kept.widths)
		}

		// Nor does a layout start for content that no longer needs one.
		held, release = gate(t)
		r.hold["running"] = held
		s.do(func() {
			s.queue.Prepare(document(t, "running", true), r.render)
			s.frame(20, other)
			other.show(line("passive"))
		})
		release()
		s.do(func() {})
		if len(replaced.widths) != 0 || other.retried != 0 {
			t.Errorf("laid out at %v after its content had been replaced", replaced.widths)
		}
	})
}

// uncooperative replaces its layout and then neither returns nor heeds its context.
type uncooperative struct{ body }

func (u *uncooperative) PrepareWidth(_ context.Context, width int) error {
	u.width.Store(int64(width))
	<-u.hold
	return nil
}

func TestAFrameWaitsForAWorkerThatCanStillReplaceItsLayout(t *testing.T) {
	inSession(t, 0, func(s *session) {
		held, release := gate(t)
		changing := &uncooperative{body{hold: held}}
		shown := showing(changing)
		s.do(func() { s.frame(screenWidth, shown) })
		s.do(func() {
			if s.frame(screenWidth, shown) {
				t.Error("painted from a layout that was still being replaced")
			}
			s.scope.Close()
		})
		s.do(func() {
			if s.frame(screenWidth, shown) {
				t.Error("took a revoked delivery for the end of the worker")
			}
		})
		release()
		synctest.Wait()
		s.do(func() {
			if !s.frame(screenWidth, shown) {
				t.Error("a worker whose delivery was revoked held the last frame back")
			}
		})
	})
}

func TestAFailedLayoutIsNotTriedAgainUntilSomethingElseIsAskedFor(t *testing.T) {
	inSession(t, 0, func(s *session) {
		broken, replacement := &body{err: errBroken}, &body{}
		shown := showing(broken)
		s.do(func() { s.frame(screenWidth, shown) })
		s.do(func() {
			for range 20 {
				if ready, err := s.queue.Ready(screenWidth, shown); ready || !errors.Is(err, errBroken) {
					t.Errorf("ready=%t err=%v", ready, err)
				}
			}
		})
		if len(broken.widths) != 1 || shown.retried != 0 {
			t.Errorf("laid out at %v and retried %d times", broken.widths, shown.retried)
		}
		s.do(func() {
			shown.show(replacement)
			if s.frame(screenWidth, shown) {
				t.Error("the replacement was laid out already")
			}
		})
		s.do(func() {
			if !s.frame(screenWidth, shown) {
				t.Error("the failure of the old body outlived it")
			}
		})
	})
}

func TestAFailureEndsWithTheFrameItWasAbout(t *testing.T) {
	inSession(t, 0, func(s *session) {
		held, release := gate(t)
		failing := &body{hold: held, err: errBroken}
		shown, newer := showing(failing), showing(&body{})
		s.do(func() { s.frame(40, shown) })
		s.do(func() { s.frame(40, newer) })
		release()
		s.do(func() {})
		s.do(func() {
			if !s.frame(40, newer) {
				t.Error("a frame inherited the failure of the one it replaced")
			}
			if s.frame(40, shown) {
				t.Error("painted without a layout")
			}
		})
		s.do(func() {
			if _, err := s.queue.Ready(40, shown); !errors.Is(err, errBroken) {
				t.Errorf("err = %v", err)
			}
		})

		// The body can be laid out by now, and every width is asked for once.
		failing.err = nil
		for _, width := range []int{80, 40} {
			s.do(func() { s.frame(width, shown) })
			s.do(func() {
				if !s.frame(width, shown) {
					t.Errorf("no layout at %d", width)
				}
			})
		}
		if !slices.Equal(failing.widths, []int{40, 40, 80, 40}) {
			t.Errorf("laid out at %v", failing.widths)
		}
	})
}

func TestAFrameThatFailedIsNotKept(t *testing.T) {
	inSession(t, 0, func(s *session) {
		failed := func() weak.Pointer[page] {
			shown := showing(&body{err: errBroken})
			s.do(func() { s.frame(screenWidth, shown) })
			return weak.Make(shown)
		}()
		s.do(func() { s.frame(screenWidth, showing(line("passive"))) })
		runtime.GC()
		if failed.Value() != nil {
			t.Error("the queue still holds content that is no longer shown")
		}
		runtime.KeepAlive(s.queue)
	})
}

func TestALayoutThatCannotStartIsAnError(t *testing.T) {
	inSession(t, 1, func(s *session) {
		s.do(func() {
			if ready, err := s.queue.Ready(screenWidth, showing(&body{})); ready || !errors.Is(err, program.ErrCapacity) {
				t.Errorf("no resources: ready=%t err=%v", ready, err)
			}
		})
	})
	inSession(t, 0, func(s *session) {
		s.do(func() {
			s.scope.Close()
			if ready, err := s.queue.Ready(screenWidth, showing(&body{})); ready || !errors.Is(err, program.ErrScopeClosed) {
				t.Errorf("closed scope: ready=%t err=%v", ready, err)
			}
		})
	})
}

func TestASessionCanEndDuringALayout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		held, release := gate(t)
		started := make(chan *program.InlineRuntime, 1)
		app := program.InlineConfig{Host: uitest.New(t, uitest.Config{Width: screenWidth, Height: 8}), Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
			scope, err := runtime.NewScope(program.ScopeConfig{})
			if err != nil {
				return scene.Element{}, err
			}
			queue, shown := preparation.New(preparation.Config{Runtime: runtime.Runtime, Scope: scope}), showing(&body{hold: held})
			started <- runtime
			return scene.NewElement(scene.ElementConfig{Paint: func(scene.Frame) { t.Error("painted without a layout") }}),
				runtime.SetFramePreparation(func(width, _ int) (bool, error) { return queue.Ready(width, shown) })
		}}
		run := uitest.Start(t, app.Run)
		runtime := uitest.Await(run, "the session", started)
		synctest.Wait()
		runtime.Quit()
		run.Wait()
		release()
	})
}

// A transcript hands finished content over to the scrollback only with a layout. It
// does not ask again unless the queue tells it that the layout has arrived.
func TestATranscriptPublishesOnceItsContentHasBeenLaidOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		host := uitest.New(t, uitest.Config{Width: 4, Height: 8})
		cold := &body{}
		items := make(chan *base.TranscriptItem, 1)
		app := program.InlineConfig{Host: host, Build: func(runtime *program.InlineRuntime) (scene.Element, error) {
			scope, err := runtime.NewScope(program.ScopeConfig{})
			if err != nil {
				return scene.Element{}, err
			}
			queue := preparation.New(preparation.Config{Runtime: runtime.Runtime, Scope: scope})
			transcript := base.NewTranscript(base.TranscriptConfig{Publisher: runtime.Publisher()})
			item, err := transcript.Add(cold)
			if err != nil {
				return scene.Element{}, err
			}
			items <- item
			return transcript.Element(), runtime.SetFramePreparation(func(width, _ int) (bool, error) { return queue.Ready(width, transcript) })
		}}
		item := uitest.Await(uitest.Start(t, app.Run), "the transcript", items)
		if _, err := host.Repaint(t.Context()); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if _, published := item.Receipt(); !published || !slices.Equal(cold.widths, []int{4}) {
			t.Errorf("published=%t, laid out at %v", published, cold.widths)
		}
	})
}
