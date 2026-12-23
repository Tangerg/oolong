package base

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestTranscriptCloseReleasesItsCommittedContentProjection(t *testing.T) {
	scenes := scenetest.For(t)

	transcript := NewTranscript(TranscriptConfig{})
	item, err := transcript.Add(&retainedBlock{payload: []byte("retired body")})
	testcheck.NoError(t, err)
	root := scenes.Mount(transcript)
	defer root.Root.Close()
	root.Draw(grid.NewSurface(20, 3).View())
	retained := transcript.Layout()
	if retained.Block(item.ID()) == nil {
		t.Fatal("committed layout has no retained body")
	}
	transcript.Close()
	if transcript.geometry.Value().blocks.Len() != 0 || transcript.presentation.Value().layout.blocks.Len() != 0 {
		t.Fatal("closed transcript still owns content through its committed projections")
	}
	if retained.Block(item.ID()) == nil {
		t.Fatal("closing an owner changed a caller's immutable layout")
	}
}
