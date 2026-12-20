package base_test

import (
	"errors"
	"math"
	"runtime"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type measuredTranscriptBlock struct {
	rows    int
	measure func()
}

func (b *measuredTranscriptBlock) HeightForWidth(int) int {
	if b.measure != nil {
		b.measure()
	}
	return b.rows
}
func (*measuredTranscriptBlock) Draw(grid.View) {}

type widthDependentTranscriptBlock struct{}

func (widthDependentTranscriptBlock) HeightForWidth(width int) int {
	if width < 20 {
		return math.MaxInt
	}
	return 1
}

func (widthDependentTranscriptBlock) Draw(grid.View) {}

func TestTranscriptNavigationRefusesMutationDuringFreshMeasurement(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	first := transcriptAdd(t, m, transcriptBody("first")).ID()
	m.Scroll().ToTop()
	m.SetCurrent(first)
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 20, 1, 1)
	last := transcriptAdd(t, m, &measuredTranscriptBlock{rows: 1, measure: m.Scroll().ToBottom}).ID()
	func() {
		defer func() {
			if got, _ := recover().(error); !errors.Is(got, scene.ErrBusy) {
				t.Fatalf("mutation during measurement returned %v, want ErrBusy", got)
			}
		}()
		m.Do(base.SelectLast)
	}()
	if id, _ := m.Current(); id != first || m.Scroll().FollowingEnd() {
		t.Fatal("refused measurement changed the current item or reading intent")
	}
	testcheck.NoError(t, m.Replace(last, transcriptBody("last")))
	if !m.Do(base.SelectLast) || current(t, m) != last {
		t.Fatal("valid navigation after refused measurement failed")
	}
}

func TestTranscriptStageRejectsUnrepresentableRows(t *testing.T) {
	for _, mode := range []string{"retained prefix", "retired prefix"} {
		t.Run(mode, func(t *testing.T) {
			transcript := transcriptModel(t, base.TranscriptConfig{})
			transcriptAdd(t, transcript, &measuredTranscriptBlock{rows: 2})
			item := transcriptAdd(t, transcript, widthDependentTranscriptBlock{})
			root := transcriptScene(t, transcript)
			transcriptCommit(t, root, 20, 1, 1)
			if mode == "retired prefix" {
				if removed := transcript.DiscardBefore(item.ID()); removed != 1 {
					t.Fatalf("retired %d items, want 1", removed)
				}
				transcriptCommit(t, root, 20, 1, 2)
			}

			before := transcript.Layout()
			func() {
				defer func() {
					if recover() == nil {
						t.Error("accepted overflowing transcript coordinates")
					}
				}()
				candidate, err := root.Prepare(grid.NewSurface(10, 1).View())
				if err != nil {
					t.Fatalf("prepare returned an unexpected error: %v", err)
				}
				candidate.Abort()
			}()
			if after := transcript.Layout(); !after.SameProjection(before) || after.EndRow() != 3 {
				t.Fatalf("overflow replaced committed geometry: width %d, end row %d", after.Width(), after.EndRow())
			}
			transcriptCommit(t, root, 30, 1, 3)
			if top, rows, ok := transcript.Layout().Extent(item.ID()); top != 2 || rows != 1 || !ok {
				t.Fatalf("valid retry extent = %d, %d, %v", top, rows, ok)
			}
		})
	}
}

func TestTranscriptStageAllowsTheLastRepresentableEnd(t *testing.T) {
	transcript := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, transcript, &measuredTranscriptBlock{rows: math.MaxInt - 1})
	item := transcriptAdd(t, transcript, &measuredTranscriptBlock{rows: 1})
	transcriptCommit(t, transcriptScene(t, transcript), 20, 1, 1)
	geometry := transcript.Layout()
	if id, offset, ok := geometry.At(math.MaxInt - 1); geometry.EndRow() != math.MaxInt || id != item.ID() || offset != 0 || !ok {
		t.Fatalf("end row %d, last row = %d, %d, %v", geometry.EndRow(), id, offset, ok)
	}
}

func TestTranscriptRevealRejectsAnUnrepresentableTargetBeforeNavigation(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	first := transcriptAdd(t, m, transcriptBody("first")).ID()
	m.SetCurrent(first)
	transcriptCommit(t, transcriptScene(t, m), 20, 1, 1)
	last := transcriptAdd(t, m, &measuredTranscriptBlock{rows: math.MaxInt}).ID()
	mustPanic(t, func() { m.RevealBlock(last) })
	mustPanic(t, func() { m.Do(base.SelectLast) })
	if current(t, m) != first || !m.Scroll().FollowingEnd() {
		t.Fatal("unrepresentable navigation changed the current item or scroll intent")
	}
}

func TestTranscriptRemeasurementPublishesOneCompleteRowSpace(t *testing.T) {
	for _, exit := range []string{"panic", "Goexit"} {
		t.Run(exit, func(t *testing.T) {
			transcript := transcriptModel(t, base.TranscriptConfig{})
			first, second := &measuredTranscriptBlock{rows: 1}, &measuredTranscriptBlock{rows: 1}
			a, b := transcriptAdd(t, transcript, first), transcriptAdd(t, transcript, second)
			root := transcriptScene(t, transcript)
			transcriptCommit(t, root, 20, 4, 1)
			first.rows = 3
			second.measure = func() {
				if exit == "Goexit" {
					runtime.Goexit()
				}
				panic("measurement interrupted")
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() {
					got := recover()
					if (exit == "panic" && got != "measurement interrupted") || (exit == "Goexit" && got != nil) {
						t.Errorf("exit=%v", got)
					}
				}()
				_, _ = root.Prepare(grid.NewSurface(10, 4).View())
				t.Error("interrupted measurement returned")
			}()
			<-done
			if top, rows, ok := transcript.Layout().Extent(a.ID()); !ok || top != 0 || rows != 1 {
				t.Fatalf("first extent=%d,%d,%v", top, rows, ok)
			}
			if top, rows, ok := transcript.Layout().Extent(b.ID()); !ok || top != 1 || rows != 1 || transcript.Layout().Height() != 2 {
				t.Fatalf("second extent=%d,%d,%v", top, rows, ok)
			}
			second.measure = nil
			transcriptCommit(t, root, 10, 4, 2)
			if top, rows, ok := transcript.Layout().Extent(b.ID()); !ok || top != 3 || rows != 1 || transcript.Layout().Height() != 4 {
				t.Fatalf("settled extent=%d,%d,%v", top, rows, ok)
			}
		})
	}
}

func TestRecoveredTranscriptMeasurementCannotCommitAnEmptyLayout(t *testing.T) {
	transcript := transcriptModel(t, base.TranscriptConfig{})
	block := &measuredTranscriptBlock{rows: 2}
	item := transcriptAdd(t, transcript, block)
	width := 20
	element := transcript.Element()
	element.SetPaint(func(frame scene.Frame) {
		defer func() {
			if got := recover(); got != nil && got != "measurement interrupted" {
				panic(got)
			}
		}()
		transcript.Stage(frame, width)
	})
	root, err := scene.NewRoot(scene.RootConfig{Element: element})
	testcheck.NoError(t, err)
	defer root.Close()
	transcriptCommit(t, root, width, 2, 1)
	block.measure = func() { panic("measurement interrupted") }
	width = 10
	transcriptCommit(t, root, width, 2, 2)
	if transcript.Layout().Width() != 20 || transcript.Layout().Height() != 2 || transcript.Item(item.ID()).Body() != block {
		t.Fatal("recovered measurement committed an empty layout")
	}
	block.measure = nil
	transcriptCommit(t, root, width, 2, 3)
	if transcript.Layout().Width() != 10 || transcript.Layout().Height() != 2 {
		t.Fatal("failed measurement prevented later placement")
	}
}
