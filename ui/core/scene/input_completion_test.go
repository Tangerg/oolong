package scene_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func inputProjection(t *testing.T, history int) (*scene.Root, *int, *int) {
	t.Helper()
	value, hit := 1, 0
	var projection scene.Snapshot[int]
	r, err := scene.NewRoot(scene.RootConfig{InputHistory: history, Element: scene.NewElement(scene.ElementConfig{
		Paint: func(frame scene.Frame) { projection.Stage(frame, value) },
		Handle: func(event scene.Event) scene.EventResult {
			if mouse, ok := event.Input().(input.Mouse); ok && mouse.Action == input.MouseDown {
				hit, _ = event.Read(&projection)
				return scene.EventResult{Consumed: true}
			}
			return scene.EventResult{}
		},
	})})
	testcheck.NoError(t, err)
	t.Cleanup(r.Close)
	return r, &value, &hit
}

func mouseAt(r *scene.Root, at time.Time, sequence uint64) scene.CapturedInput {
	return r.CaptureInput(input.Mouse{Action: input.MouseDown, At: at}, func(asked time.Time) (uint64, bool) {
		return sequence, asked.Equal(at)
	})
}

func TestZeroByteGeometryUsesItsAdmissionTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, value, hit := inputProjection(t, 0)
		draw(t, r, 1, 1, 1)
		r.Wrote(1)
		time.Sleep(time.Nanosecond)
		oldArrival := time.Now()
		captured := mouseAt(r, oldArrival, 1)
		time.Sleep(time.Nanosecond)
		*value = 2
		draw(t, r, 1, 1, 0)
		time.Sleep(time.Nanosecond)
		r.HandleInput(mouseAt(r, time.Now(), 1))
		if *hit != 2 {
			t.Fatalf("new zero-byte geometry = %d", *hit)
		}
		r.HandleInput(mouseAt(r, oldArrival, 1))
		if *hit != 1 {
			t.Fatalf("delayed input acquired later zero-byte geometry: %d", *hit)
		}
		r.HandleInput(captured)
		if *hit != 1 {
			t.Fatalf("captured input lost its immutable geometry: %d", *hit)
		}
	})
}

func TestEqualAdmissionTimestampsCannotSelectGeometryInEitherOrder(t *testing.T) {
	for _, admission := range []struct {
		name     string
		sequence uint64
	}{
		{name: "output", sequence: 2},
		{name: "zero byte", sequence: 0},
	} {
		for _, beforeAdmission := range []bool{false, true} {
			order := "input after admission"
			if beforeAdmission {
				order = "input before admission"
			}
			t.Run(admission.name+"/"+order, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					r, value, hit := inputProjection(t, 0)
					draw(t, r, 1, 1, 1)
					r.Wrote(1)
					time.Sleep(time.Nanosecond)
					arrival := time.Now()
					*value = 2
					draw(t, r, 1, 1, admission.sequence)
					if !beforeAdmission {
						arrival = time.Now()
					}
					written := max(admission.sequence, 1)
					r.HandleInput(mouseAt(r, arrival, written))
					if *hit != 0 {
						t.Fatalf("equal admission timestamp selected projection %d", *hit)
					}
					time.Sleep(time.Nanosecond)
					r.HandleInput(mouseAt(r, time.Now(), written))
					if *hit != 2 {
						t.Fatalf("distinct later timestamp selected projection %d, want 2", *hit)
					}
				})
			})
		}
	}
}

func TestCompletedWriteDuringAdmissionIdentifiesOnlyItsOwnMap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, value, hit := inputProjection(t, 0)
		draw(t, r, 1, 1, 1)
		r.Wrote(1)
		*value = 2
		candidate, err := r.Prepare(grid.NewSurface(1, 1).View())
		testcheck.NoError(t, err)
		time.Sleep(time.Nanosecond)
		arrival := time.Now()
		captured := mouseAt(r, arrival, 2)
		previous := mouseAt(r, arrival, 1)
		other := mouseAt(r, arrival, 3)
		time.Sleep(time.Nanosecond)
		candidate.Commit(2)
		r.HandleInput(previous)
		r.HandleInput(other)
		if *hit != 0 {
			t.Fatalf("unrelated writer evidence authorized projection %d", *hit)
		}
		r.HandleInput(captured)
		if *hit != 2 {
			t.Fatalf("report queued before commit hit projection %d", *hit)
		}
		*hit = 0
		r.HandleInput(mouseAt(r, arrival, 2))
		if *hit != 2 {
			t.Fatalf("report delivered after commit hit projection %d", *hit)
		}
		*hit = 0
		time.Sleep(time.Nanosecond)
		r.HandleInput(mouseAt(r, time.Now(), 2))
		if *hit != 2 {
			t.Fatalf("committed geometry still waited for the owner's Wrote notification: %d", *hit)
		}
		candidate, err = r.Prepare(grid.NewSurface(1, 1).View())
		testcheck.NoError(t, err)
		*hit = 0
		time.Sleep(time.Nanosecond)
		duringAdmission := mouseAt(r, time.Now(), 2)
		abandoned := mouseAt(r, time.Now(), 3)
		candidate.Abort()
		r.HandleInput(duringAdmission)
		r.HandleInput(abandoned)
		if *hit != 0 {
			t.Fatal("aborting a frame retroactively authorized input from its admission gap")
		}
		r.HandleInput(mouseAt(r, time.Now(), 1))
		if *hit != 1 {
			t.Fatalf("aborting a frame lost the older history entry: %d", *hit)
		}
		r.HandleInput(mouseAt(r, time.Now(), 2))
		if *hit != 2 {
			t.Fatal("aborted admission kept its coordinate barrier")
		}
	})
}

func TestReusedWriterPrefixCannotProveNewGeometryDuringAdmission(t *testing.T) {
	for _, sequence := range []uint64{0, 1} {
		synctest.Test(t, func(t *testing.T) {
			r, value, hit := inputProjection(t, 0)
			draw(t, r, 1, 1, 1)
			r.Wrote(1)
			*value = 2
			candidate, err := r.Prepare(grid.NewSurface(1, 1).View())
			testcheck.NoError(t, err)
			time.Sleep(time.Nanosecond)
			held := mouseAt(r, time.Now(), 1)
			time.Sleep(time.Nanosecond)
			candidate.Commit(sequence)
			r.HandleInput(held)
			if *hit != 0 {
				t.Fatalf("commit %d reused a previous receipt for projection %d", sequence, *hit)
			}
		})
	}
}

func TestInputHistoryKeepsCapturedMapsAndRejectsEvictedEvidence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, value, hit := inputProjection(t, 2)
		draw(t, r, 1, 1, 1)
		time.Sleep(time.Nanosecond)
		arrival := time.Now()
		captured := mouseAt(r, arrival, 1)
		for _, sequence := range []uint64{3, 5} {
			time.Sleep(time.Nanosecond)
			*value++
			draw(t, r, 1, 1, sequence)
		}
		r.Wrote(7)
		r.HandleInput(mouseAt(r, arrival, 1))
		if *hit != 0 {
			t.Fatal("evicted evidence acquired a newer hit map")
		}
		r.HandleInput(captured)
		if *hit != 1 {
			t.Fatal("history retirement revoked already captured input")
		}
		time.Sleep(time.Nanosecond)
		r.HandleInput(mouseAt(r, time.Now(), 7))
		if *hit != 3 {
			t.Fatal("non-layout writer sequences prevented association with the last layout")
		}
		*hit = 0
		r.HandleInput(r.CaptureInput(input.Mouse{Action: input.MouseDown}, func(time.Time) (uint64, bool) { return 7, false }))
		if *hit != 0 {
			t.Fatal("unknown completion used the latest written projection")
		}
	})
}
