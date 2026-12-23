package scene_test

import (
	"errors"
	"image"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestInputReadsItsWrittenProjectionRatherThanNewAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var projection scene.Snapshot[int]
		firstRow := 10
		hit := -1
		e := scene.NewElement(scene.ElementConfig{
			Paint: func(frame scene.Frame) { projection.Stage(frame, firstRow) },
			Handle: func(event scene.Event) scene.EventResult {
				mouse, ok := event.Input().(input.Mouse)
				if !ok || mouse.Action != input.MouseDown {
					return scene.EventResult{}
				}
				row, ok := event.Read(&projection)
				if !ok {
					t.Fatal("input lost its presentation projection")
				}
				hit = row + mouse.Pos.Y
				return scene.EventResult{Consumed: true}
			},
		})
		r := root(t, e)
		draw(t, r, 10, 2, 1)
		r.Wrote(1)
		time.Sleep(time.Nanosecond)
		click := capture(r, input.Mouse{Action: input.MouseDown, Pos: image.Pt(0, 1)})
		firstRow = 20
		draw(t, r, 10, 2, 2)
		if projection.Value() != 20 {
			t.Fatal("logical projection did not commit")
		}
		r.Wrote(2)
		r.HandleInput(click)
		if hit != 11 {
			t.Fatalf("old click used a newly admitted scrolling offset: %d", hit)
		}
	})
}

func TestBufferedMouseTimestampAndGeometryInvalidation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var projection scene.Snapshot[int]
		value, hit := 1, 0
		e := scene.NewElement(scene.ElementConfig{
			Paint: func(frame scene.Frame) { projection.Stage(frame, value) },
			Handle: func(event scene.Event) scene.EventResult {
				if v, ok := event.Read(&projection); ok {
					hit = v
				}
				return scene.EventResult{Consumed: true}
			},
		})
		r, err := scene.NewRoot(scene.RootConfig{Element: e, InputHistory: 2})
		testcheck.NoError(t, err)
		defer r.Close()
		draw(t, r, 5, 1, 1)
		r.Wrote(1)
		time.Sleep(time.Nanosecond)
		at := time.Now()
		value = 2
		draw(t, r, 5, 1, 2)
		r.Wrote(2)
		old := r.CaptureInput(input.Mouse{Action: input.MouseDown, At: at}, func(time.Time) (uint64, bool) { return 1, true })
		r.HandleInput(old)
		if hit != 1 {
			t.Fatalf("buffer delay rewrote arrival geometry: %d", hit)
		}
		time.Sleep(time.Nanosecond)
		queued := capture(r, input.Mouse{Action: input.MouseDown})
		r.InvalidateGeometry()
		hit = 0
		r.HandleInput(queued)
		if hit != 0 {
			t.Fatal("resize reused an invalidated coordinate space")
		}
		draw(t, r, 6, 2, 3)
		r.Wrote(3)
		r.HandleInput(r.CaptureInput(input.Mouse{Action: input.MouseDown, At: at}, func(time.Time) (uint64, bool) { return 1, true }))
		if hit != 0 {
			t.Fatal("expired timestamp was reinterpreted against newer geometry")
		}
	})
}

func TestSnapshotProducerAndBorrowLifetimeAreExplicit(t *testing.T) {
	var snapshot scene.Snapshot[int]
	var held scene.Frame
	var staged *scene.Staged[int]
	e := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { held = frame; staged = snapshot.Stage(frame, 1); staged.Set(2) }})
	r := root(t, e)
	p, err := r.Prepare(grid.NewSurface(1, 1).View())
	testcheck.NoError(t, err)
	panics := func(f func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Error("expired frame operation did not panic")
			}
		}()
		f()
	}
	panics(func() { staged.Set(3) })
	panics(func() { snapshot.Stage(held, 3) })
	other := root(t, scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		snapshot.Stage(frame, 3)
	}}))
	panics(func() { _, _ = other.Prepare(grid.NewSurface(1, 1).View()) })
	p.Commit(0)
	if snapshot.Value() != 2 {
		t.Fatal("single producer refinement was not committed")
	}
	duplicate := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { snapshot.Stage(frame, 1); snapshot.Stage(frame, 2) }})
	testcheck.NoError(t, r.SetContent(duplicate))
	panics(func() { _, _ = r.Prepare(grid.NewSurface(1, 1).View()) })
	if snapshot.Value() != 2 {
		t.Fatal("duplicate producer partially committed")
	}
}

func TestProjectionRequiresALiveLeaseAndSnapshot(t *testing.T) {
	var absent *scene.Snapshot[int]
	var current scene.Snapshot[int]
	var expired scene.Frame
	e := scene.NewElement(scene.ElementConfig{Paint: func(f scene.Frame) {
		expired = f
		defer func() {
			if got, _ := recover().(error); !errors.Is(got, scene.ErrInvalid) {
				t.Fatalf("nil snapshot panic = %v", got)
			}
		}()
		absent.Stage(f, 1)
	}})
	r := root(t, e)
	p, err := r.Prepare(grid.NewSurface(1, 1).View())
	testcheck.NoError(t, err)
	p.Commit(0)
	for _, f := range []scene.Frame{{}, expired} {
		if err := e.CheckProjection(f); !errors.Is(err, scene.ErrInvalid) {
			t.Errorf("invalid frame error = %v", err)
		}
		func() {
			defer func() {
				if got, _ := recover().(error); !errors.Is(got, scene.ErrInvalid) {
					t.Errorf("invalid frame panic = %v", got)
				}
			}()
			current.Stage(f, 2)
		}()
	}
}

func TestALaterPainterReadsWhatTheFrameHasStaged(t *testing.T) {
	var snapshot scene.Snapshot[int]
	var held scene.Frame
	refused := func(when string, frame scene.Frame) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("a candidate was read %s", when)
			}
		}()
		snapshot.Candidate(frame)
	}
	value := 1
	read := scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		held = frame
		if got := snapshot.Candidate(frame); got != value {
			t.Errorf("the child read %d, want the %d its parent staged", got, value)
		}
	}})
	r := root(t, scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{item("child", read)},
		Element: scene.ElementConfig{Paint: func(frame scene.Frame) {
			refused("before anything was staged", frame)
			snapshot.Stage(frame, value)
		}},
	}).Element())
	first, err := r.Prepare(grid.NewSurface(1, 1).View())
	testcheck.NoError(t, err)
	refused("after its painter returned", held)
	first.Commit(0)
	// The frame before this one is no candidate, even though its value is committed.
	value = 2
	second, err := r.Prepare(grid.NewSurface(1, 1).View())
	testcheck.NoError(t, err)
	second.Abort()
	if snapshot.Value() != 1 {
		t.Fatalf("an aborted frame published %d", snapshot.Value())
	}
}

// Two roots can prepare a frame at the same time, and either can still be aborted.
func TestAFrameCannotReadWhatAnotherRootHasStaged(t *testing.T) {
	var staged, copied scene.Snapshot[int]
	one := root(t, scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { staged.Stage(frame, 1) }}))
	other := root(t, scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		defer func() {
			if got := recover(); got != "scene: snapshot has no candidate in this frame" {
				t.Errorf("panic = %v", got)
			}
		}()
		copied.Stage(frame, staged.Candidate(frame))
	}}))
	first, err := one.Prepare(grid.NewSurface(1, 1).View())
	testcheck.NoError(t, err)
	second, err := other.Prepare(grid.NewSurface(1, 1).View())
	testcheck.NoError(t, err)
	second.Commit(1)
	first.Abort()
	if staged.Value() != 0 || copied.Value() != 0 {
		t.Fatalf("a value that was aborted as %d is in force elsewhere as %d", staged.Value(), copied.Value())
	}
}
