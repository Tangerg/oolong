package preparation_test

import (
	"context"
	"errors"
	"iter"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/preparation"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/uitest"
)

const screenWidth = 40

// session is a running program with a queue, inside a synctest bubble.
type session struct {
	t       *testing.T
	queue   *preparation.Queue
	runtime *program.Runtime
	scope   *program.Scope
	host    *uitest.Host
}

// inSession runs test in a bubble. Resources bounds what the program accepts, and
// the queue's scope is the first of them; zero selects the default.
func inSession(t *testing.T, resources int, test func(*session)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		s := &session{t: t, host: uitest.New(t, uitest.Config{Width: screenWidth, Height: 8})}
		ready := make(chan struct{})
		app := program.ScreenConfig{Host: s.host, Resources: resources, Build: func(runtime *program.Runtime) (scene.Element, error) {
			scope, err := runtime.NewScope(program.ScopeConfig{})
			if err != nil {
				return scene.Element{}, err
			}
			s.runtime, s.scope = runtime, scope
			s.queue = preparation.New(preparation.Config{Runtime: runtime, Scope: scope})
			close(ready)
			return scene.NewElement(scene.ElementConfig{}), nil
		}}
		uitest.Await(uitest.Start(t, app.Run), "the queue", ready)
		test(s)
	})
}

// do runs fn on the UI owner and then lets everything that can finish do so.
func (s *session) do(fn func()) {
	s.t.Helper()
	if err := s.runtime.Dispatcher().Invoke(s.t.Context(), func() error { fn(); return nil }); err != nil {
		s.t.Fatal(err)
	}
	synctest.Wait()
}

func (s *session) resize(width int) {
	s.t.Helper()
	if !s.host.Resize(width, 8) {
		s.t.Fatal("host refused resize")
	}
	synctest.Wait()
}

// frame asks what a frame asks and expects no error.
func (s *session) frame(width int, shown preparation.Content) bool {
	s.t.Helper()
	ready, err := s.queue.Ready(width, shown)
	if err != nil {
		s.t.Errorf("Ready at %d: %v", width, err)
	}
	return ready
}

func document(t *testing.T, source string, ended bool) *content.StreamDocument {
	t.Helper()
	document, err := content.NewStreamDocument(content.StreamConfig{})
	if err == nil {
		err = document.Append([]byte(source))
	}
	if err == nil && ended {
		err = document.End(nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return document
}

type line string

func (line) HeightForWidth(int) int   { return 1 }
func (body line) Draw(view grid.View) { view.Text(0, 0, string(body), grid.Style{}) }

func plain(_ context.Context, source string, _ grid.Drawable) (grid.Drawable, error) {
	return line(source), nil
}

// renderer records what it was given and holds the sources it was told to hold.
type renderer struct {
	sources []string
	earlier []grid.Drawable
	peak    int32
	running atomic.Int32
	hold    map[string]<-chan struct{}
}

func (r *renderer) render(ctx context.Context, source string, earlier grid.Drawable) (grid.Drawable, error) {
	r.peak = max(r.peak, r.running.Add(1))
	defer r.running.Add(-1)
	r.sources, r.earlier = append(r.sources, source), append(r.earlier, earlier)
	if gate := r.hold[source]; gate != nil {
		<-gate
	}
	return line(source), context.Cause(ctx)
}

func gate(t *testing.T) (<-chan struct{}, func()) {
	t.Helper()
	held := make(chan struct{})
	release := sync.OnceFunc(func() { close(held) })
	t.Cleanup(release)
	return held, release
}

// body memoizes the layout of one width, as rendered Markdown does. It cannot be
// painted at any other.
type body struct {
	width  atomic.Int64
	widths []int
	hold   <-chan struct{}
	err    error
}

func prepared(width int) *body {
	b := &body{}
	b.width.Store(int64(width))
	return b
}

func (b *body) PrepareWidth(ctx context.Context, width int) error {
	b.widths = append(b.widths, width)
	if b.hold != nil {
		<-b.hold
	}
	if b.err != nil {
		return b.err
	}
	if err := context.Cause(ctx); err != nil {
		return err
	}
	b.width.Store(int64(width))
	return nil
}

func (b *body) PreparedLayout(width int) (grid.Drawable, bool) {
	return rows(width), b.width.Load() == int64(width)
}
func (*body) HeightForWidth(int) int { panic("measured without a layout") }
func (*body) Draw(grid.View)         { panic("painted without a layout") }

// rows is a layout, as tall as it is wide.
type rows int

func (height rows) HeightForWidth(int) int { return int(height) }
func (rows) Draw(grid.View)                {}

// page is what a frame paints.
type page struct {
	bodies   []grid.Drawable
	revision uint64
	retried  int
}

func showing(bodies ...grid.Drawable) *page { return &page{bodies: bodies} }

func (p *page) show(bodies ...grid.Drawable) {
	p.bodies = bodies
	p.revision++
}

func (p *page) Bodies() iter.Seq[grid.Drawable] { return slices.Values(p.bodies) }
func (p *page) ContentRevision() uint64         { return p.revision }
func (p *page) RetryPublication()               { p.retried++ }

var errBroken = errors.New("broken")
