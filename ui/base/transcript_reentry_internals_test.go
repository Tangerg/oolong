package base

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestTranscriptInputRejectsPresentationReentryBeforeChangingGesture(t *testing.T) {
	transcript := NewTranscript(TranscriptConfig{})
	transcript.selection.clicks.count = 2
	transcript.Selection().Begin(TextPoint{})
	transcript.Element().SetPaint(func(scene.Frame) {
		defer func() {
			if recover() == nil {
				t.Error("paint changed interaction state")
			}
		}()
		transcript.Handle(input.Mouse{Action: input.MouseCancel})
	})
	root, err := scene.NewRoot(scene.RootConfig{Element: transcript.Element()})
	testcheck.NoError(t, err)
	defer root.Close()
	candidate, err := root.Prepare(grid.NewSurface(20, 1).View())
	testcheck.NoError(t, err)
	candidate.Abort()
	if transcript.selection.clicks.count != 2 || !transcript.Selection().Dragging() {
		t.Fatal("phase guard ran after gesture mutation")
	}
}
