package scene_test

import (
	"runtime"
	"testing"
	"weak"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func settledCandidate(t *testing.T, commit bool) (*scene.Prepared, weak.Pointer[[1024]byte]) {
	t.Helper()
	payload := new([1024]byte)
	var projection scene.Snapshot[*[1024]byte]
	r, err := scene.NewRoot(scene.RootConfig{Element: scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		projection.Stage(frame, payload)
	}})})
	testcheck.NoError(t, err)
	defer r.Close()
	candidate, err := r.Prepare(grid.NewSurface(1, 1).View())
	testcheck.NoError(t, err)
	if commit {
		candidate.Commit(0)
	} else {
		candidate.Abort()
	}
	return candidate, weak.Make(payload)
}

func TestSettledCandidatesReleaseTheirFrameContent(t *testing.T) {
	for _, completion := range []struct {
		name   string
		commit bool
	}{
		{name: "commit", commit: true},
		{name: "abort"},
	} {
		t.Run(completion.name, func(t *testing.T) {
			candidate, payload := settledCandidate(t, completion.commit)
			runtime.GC()
			if payload.Value() != nil {
				t.Fatal("a settled candidate retained its frame content after the scene closed")
			}
			candidate.Abort()
			defer func() {
				if recover() == nil {
					t.Error("settlement made a used candidate reusable")
				}
				runtime.KeepAlive(candidate)
			}()
			candidate.Commit(0)
		})
	}
}

func closedRootWithProjection(t *testing.T) (*scene.Root, weak.Pointer[[1024]byte]) {
	t.Helper()
	payload := new([1024]byte)
	r, err := scene.NewRoot(scene.RootConfig{Element: scene.NewElement(scene.ElementConfig{Semantics: func() scene.Semantic {
		runtime.KeepAlive(payload)
		return scene.Semantic{}
	}})})
	testcheck.NoError(t, err)
	r.Close()
	return r, weak.Make(payload)
}

func TestClosedRootReleasesItsProjectionCallbacks(t *testing.T) {
	r, payload := closedRootWithProjection(t)
	runtime.GC()
	if payload.Value() != nil {
		t.Fatal("closed scene retained a projection callback's captured state")
	}
	r.Close()
	runtime.KeepAlive(r)
}

// The last frame stays on the terminal, and pointer reports can still be about it.
func TestAFrameDoesNotKeepTheControlsThatHaveLeftIt(t *testing.T) {
	r := root(t, scene.Element{})
	control := func() weak.Pointer[scene.Snapshot[int]] {
		projection := new(scene.Snapshot[int])
		testcheck.NoError(t, r.SetContent(scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { projection.Stage(frame, 1) }})))
		draw(t, r, 1, 1, 1)
		r.Wrote(1)
		testcheck.NoError(t, r.SetContent(scene.Element{}))
		return weak.Make(projection)
	}()
	runtime.GC()
	if control.Value() != nil {
		t.Fatal("the frame on the terminal keeps a control that is no longer in the scene")
	}
	runtime.KeepAlive(r)
}
