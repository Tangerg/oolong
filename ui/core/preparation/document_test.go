package preparation_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/preparation"
	"github.com/Tangerg/oolong/ui/core/program"
)

func TestAQueueNeedsItsRuntimeAndScope(t *testing.T) {
	inSession(t, 0, func(s *session) {
		for name, cfg := range map[string]preparation.Config{
			"runtime": {Scope: s.scope}, "scope": {Runtime: s.runtime},
		} {
			func() {
				defer func() {
					if recover() == nil {
						t.Errorf("built a queue without a %s", name)
					}
				}()
				preparation.New(cfg)
			}()
		}
	})
}

// Source that arrives during a rendering neither cancels it nor keeps it out: it lands
// as progress. All that arrived is then rendered once, on top of the body it left.
func TestSourceThatArrivesDuringARenderingIsRenderedOnceAfterIt(t *testing.T) {
	inSession(t, 0, func(s *session) {
		held, release := gate(t)
		r := &renderer{hold: map[string]<-chan struct{}{"a": held}}
		doc := document(t, "a", false)
		var shown []grid.Drawable
		doc.Subscribe(func(change content.DocumentChange) {
			if change.Body != nil && !slices.Contains(shown, change.Body) {
				shown = append(shown, change.Body)
			}
		})
		s.do(func() { s.queue.Prepare(doc, r.render) })
		s.do(func() {
			for _, part := range []string{"b", "c"} {
				if err := doc.Append([]byte(part)); err != nil {
					t.Error(err)
				}
				s.queue.Prepare(doc, r.render)
			}
			if err := doc.End(nil); err != nil {
				t.Error(err)
			}
			s.queue.Prepare(doc, r.render)
		})
		if len(r.sources) != 1 {
			t.Fatalf("rendered %q at once", r.sources)
		}
		release()
		s.do(func() {})
		if !slices.Equal(r.sources, []string{"a", "abc"}) || !slices.Equal(r.earlier, []grid.Drawable{nil, line("a")}) {
			t.Errorf("rendered %q on top of %q", r.sources, r.earlier)
		}
		if !slices.Equal(shown, []grid.Drawable{line("a"), line("abc")}) || doc.Current().State != content.Final {
			t.Errorf("showed %q and ended %v", shown, doc.Current().State)
		}
	})
}

func TestDocumentsAreRenderedOneAtATimeInTheOrderTheyAsked(t *testing.T) {
	inSession(t, 0, func(s *session) {
		r := &renderer{}
		first, second, third := document(t, "first", true), document(t, "second", true), document(t, "third", true)
		// What a delivery asks for waits until the delivery is over.
		first.Subscribe(func(change content.DocumentChange) {
			if change.State.Settled() {
				s.queue.Prepare(second, r.render)
				s.queue.Prepare(third, r.render)
			}
		})
		s.do(func() { s.queue.Prepare(first, r.render) })
		if !slices.Equal(r.sources, []string{"first", "second", "third"}) || r.peak != 1 {
			t.Errorf("rendered %q, up to %d at once", r.sources, r.peak)
		}
	})
}

func TestARefreshDropsTheRunningRenderingAndKeepsTheLatestRenderer(t *testing.T) {
	inSession(t, 0, func(s *session) {
		held, release := gate(t)
		old := &renderer{hold: map[string]<-chan struct{}{"source": held}}
		doc := document(t, "source", true)
		s.do(func() { s.queue.Prepare(doc, old.render) })
		s.do(func() {
			doc.Refresh()
			s.queue.Prepare(doc, func(context.Context, string, grid.Drawable) (grid.Drawable, error) {
				t.Error("used a renderer that had been replaced")
				return line("replaced"), nil
			})
			doc.Refresh()
			s.queue.Prepare(doc, func(context.Context, string, grid.Drawable) (grid.Drawable, error) { return line("new"), nil })
		})
		release()
		s.do(func() {})
		if got := doc.Current(); got.Body != line("new") || got.BodyRevision != 1 {
			t.Fatalf("the refresh left %+v", got)
		}
		// A settled document can be refreshed too.
		s.do(func() {
			doc.Refresh()
			s.queue.Prepare(doc, func(context.Context, string, grid.Drawable) (grid.Drawable, error) { return line("newer"), nil })
		})
		if got := doc.Current(); got.Body != line("newer") || got.State != content.Final {
			t.Fatalf("a refresh after the end left %+v", got)
		}
	})
}

func TestOnlyADocumentThatStillNeedsItIsRendered(t *testing.T) {
	inSession(t, 0, func(s *session) {
		held, release := gate(t)
		r := &renderer{hold: map[string]<-chan struct{}{"blocker": held, "aborted while running": held}}
		empty, err := content.NewStreamDocument(content.StreamConfig{})
		if err != nil {
			t.Fatal(err)
		}
		done, waiting, running := document(t, "done", true), document(t, "aborted while waiting", true), document(t, "aborted while running", true)
		s.do(func() {
			if err := done.Accept(done.Snapshot().Prepare(t.Context(), plain)); err != nil {
				t.Error(err)
			}
			s.queue.Prepare(running, r.render)
			for _, doc := range []*content.StreamDocument{empty, done, waiting} {
				s.queue.Prepare(doc, r.render)
			}
			waiting.Abort(errBroken)
			running.Abort(errBroken)
		})
		release()
		s.do(func() {})
		if !slices.Equal(r.sources, []string{"aborted while running"}) {
			t.Errorf("rendered %q", r.sources)
		}
		for _, doc := range []*content.StreamDocument{waiting, running} {
			if got := doc.Current(); got.State != content.Failed || !errors.Is(got.Err(), errBroken) {
				t.Errorf("a result replaced the outcome of an aborted document: %+v", got)
			}
		}
	})
}

// Whatever goes wrong, the document says so once, and keeps what its source reported.
func TestTheDocumentCarriesEveryFailure(t *testing.T) {
	returns := func(body grid.Drawable, err error) content.Renderer {
		return func(context.Context, string, grid.Drawable) (grid.Drawable, error) { return body, err }
	}
	for _, test := range []struct {
		name      string
		resources int
		render    content.Renderer
		before    func(*session)
		want      error
	}{
		{name: "returned", render: returns(nil, errBroken), want: errBroken},
		{name: "panic", render: func(context.Context, string, grid.Drawable) (grid.Drawable, error) { panic(errBroken) }, want: program.ErrTaskAborted},
		{name: "layout", render: returns(&body{err: errBroken}, nil), want: errBroken},
		{name: "refused at once", resources: 1, render: plain, want: program.ErrCapacity},
		{name: "refused after a wait", resources: 2, render: plain, want: program.ErrCapacity, before: func(s *session) {
			s.queue.Prepare(document(t, "holds the only worker", false), plain)
		}},
		{name: "closed scope", render: plain, want: program.ErrScopeClosed, before: func(s *session) { s.scope.Close() }},
		{name: "closed scope with a worker", render: plain, want: program.ErrScopeClosed, before: func(s *session) {
			held, _ := gate(s.t)
			s.queue.Prepare(document(t, "running", false), (&renderer{hold: map[string]<-chan struct{}{"running": held}}).render)
			s.scope.Close()
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			inSession(t, test.resources, func(s *session) {
				sourceErr := errors.New("source failed")
				doc := document(t, "source", false)
				settled := 0
				s.do(func() {
					if test.before != nil {
						test.before(s)
					}
					if err := doc.End(sourceErr); err != nil {
						t.Error(err)
					}
					doc.Subscribe(func(change content.DocumentChange) {
						if change.State.Settled() {
							settled++
						}
					})
					s.queue.Prepare(doc, test.render)
				})
				if got := doc.Current(); got.State != content.Failed || !errors.Is(got.PrepareError, test.want) || !errors.Is(got.SourceError, sourceErr) || settled != 1 {
					t.Errorf("settled %d times as %+v", settled, got)
				}
			})
		})
	}
}

func TestARefusedStartDoesNotStopTheQueue(t *testing.T) {
	inSession(t, 2, func(s *session) {
		refused := []*content.StreamDocument{document(t, "one", true), document(t, "another", true)}
		accepted := document(t, "later", true)
		s.do(func() {
			occupied, err := s.runtime.NewScope(program.ScopeConfig{})
			if err != nil {
				t.Error(err)
				return
			}
			for _, doc := range refused {
				s.queue.Prepare(doc, plain)
			}
			occupied.Close()
			s.queue.Prepare(accepted, plain)
		})
		for _, doc := range refused {
			if got := doc.Current(); !errors.Is(got.Err(), program.ErrCapacity) {
				t.Errorf("refused as %+v", got)
			}
		}
		if got := accepted.Current(); got.State != content.Final {
			t.Errorf("later work ended as %+v", got)
		}
	})
}

func TestARenderedBodyArrivesLaidOutAtTheCurrentWidth(t *testing.T) {
	inSession(t, 0, func(s *session) {
		s.resize(20)
		rendered := &body{}
		doc := document(t, "source", true)
		s.do(func() {
			s.queue.Prepare(doc, func(context.Context, string, grid.Drawable) (grid.Drawable, error) { return rendered, nil })
		})
		s.do(func() {
			if doc.Current().Body != rendered || !s.frame(20, showing(rendered)) {
				t.Errorf("a new body was laid out at %v", rendered.widths)
			}
		})
	})
}
