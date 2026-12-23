package base

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// A revision places only what follows it. Copying the history again would make
// every frame of a reply cost as much as the session is long.
func TestTranscriptFrameSharesTheHistoryBeforeAChange(t *testing.T) {
	const blocks, changed = 200, 150
	scenes := scenetest.For(t)
	transcript := NewTranscript(TranscriptConfig{MaxItems: blocks})
	for range blocks {
		_, err := transcript.Add(&retainedBlock{payload: []byte("body")})
		testcheck.NoError(t, err)
	}
	root := scenes.Mount(transcript)
	surface := grid.NewSurface(20, 3)
	root.Draw(surface.View())
	before := transcript.geometry.Value()
	for _, index := range []int{changed, blocks - 1} {
		testcheck.NoError(t, transcript.Replace(before.first+BlockID(index), &retainedBlock{payload: []byte("next")}))
	}
	root.Draw(surface.View())
	after := transcript.geometry.Value()
	if shared := after.blocks.Shared(before.blocks); changed-shared >= 32 || shared > changed {
		t.Fatalf("the frame shares %d placements before block %d", shared, changed)
	}
}
