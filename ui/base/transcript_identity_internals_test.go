package base

import (
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type identityBlock struct{}

func (identityBlock) HeightForWidth(int) int { return 1 }
func (identityBlock) Draw(grid.View)         {}

func transcriptPublisher(tb testing.TB) *publication.Publisher {
	tb.Helper()
	p, err := publication.New(publication.Config{Viewport: grid.NewSurface(80, 0), MaxItems: 1})
	testcheck.NoError(tb, err)
	return p
}

func TestTranscriptReleasesTheFullAllocationAfterPrefixRetires(t *testing.T) {
	p := transcriptPublisher(t)
	if _, err := p.TryPublish(identityBlock{}); err != nil {
		t.Fatalf("p.TryPublish: %v", err)
	}
	transcript := NewTranscript(TranscriptConfig{Publisher: p, MaxItems: 2000})
	for range 2000 {
		if _, err := transcript.Add(identityBlock{}); err != nil {
			t.Fatalf("transcript.Add: %v", err)
		}
	}
	original := slices.Collect(transcript.entries.Values())
	for sequence := uint64(1); sequence <= 1900; sequence++ {
		p.Commit(p.Prepare(), sequence)
		p.Written(sequence)
		p.FlushNotifications()
	}
	if transcript.Len() != 100 {
		t.Fatalf("retained %d items", transcript.Len())
	}
	for _, item := range original[:1900] {
		if item != nil && item.source != nil {
			t.Fatal("retired prefix still retains a content payload")
		}
	}
	if transcript.entries.Capacity() > 2*transcript.Len()+64 {
		t.Fatalf("small suffix pins capacity %d", transcript.entries.Capacity())
	}
}
