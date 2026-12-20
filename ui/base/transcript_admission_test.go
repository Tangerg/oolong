package base_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestUnrelatedTailChangesDoNotRecaptureABlockedHead(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(40, 4), MaxItems: 1})
	testcheck.NoError(t, err)
	_, err = publisher.TryPublish(transcriptBody("occupied"))
	testcheck.NoError(t, err)
	publisher.FlushNotifications()
	model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
	t.Cleanup(model.Close)
	draws := 0
	head := transcriptAdd(t, model, transcriptCaptureBlock(func() { draws++ }))
	if draws != 1 || model.PublicationError() != nil {
		t.Fatalf("first attempts = %d", draws)
	}
	tail, err := model.AddPending(transcriptBody("pending"))
	testcheck.NoError(t, err)
	testcheck.NoError(t, model.Replace(tail.ID(), transcriptBody("done")))
	if !model.Complete(tail.ID()) {
		t.Fatal("could not settle tail")
	}
	if draws != 1 {
		t.Errorf("unchanged blocked head drawn %d times", draws)
	}
	for seq := uint64(1); seq <= 3; seq++ {
		batch := publisher.Prepare()
		if batch.Len() != 1 {
			t.Fatalf("batch %d size = %d", seq, batch.Len())
		}
		publisher.Commit(batch, seq)
		publisher.Written(seq)
		publisher.FlushNotifications()
	}
	first, second := admitted(t, head), admitted(t, tail)
	if first.Sequence != 2 || second.Sequence != 3 || first.State != publication.Written || second.State != publication.Written || model.Len() != 0 || draws != 2 {
		t.Fatalf("head %+v tail %+v retained %d draws %d", first, second, model.Len(), draws)
	}
}

func TestCompletingARetainedItemWakesTheSceneWithoutReplacingItsBody(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	t.Cleanup(model.Close)
	item, err := model.AddPending(transcriptBody("same"))
	testcheck.NoError(t, err)
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 15, 3, 1)
	revision := model.ContentRevision()
	changed := root.Changes()
	if !model.Complete(item.ID()) || item.State() != base.ContentRetained || model.ContentRevision() != revision {
		t.Fatal("settlement should leave the body unchanged")
	}
	select {
	case <-changed:
	default:
		t.Error("item settled without waking the scene")
	}
}

func TestInterruptedRetryDoesNotKeepAnEarlierCapacityWait(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(40, 4), MaxItems: 1})
	testcheck.NoError(t, err)
	_, err = publisher.TryPublish(transcriptBody("occupied"))
	testcheck.NoError(t, err)
	model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher})
	t.Cleanup(model.Close)
	interrupt := false
	head := transcriptAdd(t, model, transcriptCaptureBlock(func() {
		if interrupt {
			panic("capture interrupted")
		}
	}))
	publisher.Commit(publisher.Prepare(), 1)
	publisher.Written(1)
	interrupt = true
	mustPanic(t, func() { publisher.FlushNotifications() })
	interrupt = false
	tail := transcriptAdd(t, model, transcriptBody("tail"))
	if admitted(t, head).ID != 2 || model.ItemAt(0) != tail || model.Len() != 1 {
		t.Fatal("an interrupted retry still held the head behind a stale wait")
	}
}

func TestRetentionWindowDoesNotOwnTheHeadCapture(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(40, 4), MaxItems: 1})
	testcheck.NoError(t, err)
	_, err = publisher.TryPublish(transcriptBody("occupied"))
	testcheck.NoError(t, err)
	model := transcriptModel(t, base.TranscriptConfig{Publisher: publisher, KeepCompleted: 1})
	t.Cleanup(model.Close)
	draws := 0
	head := transcriptAdd(t, model, transcriptCaptureBlock(func() { draws++ }))
	following := transcriptAdd(t, model, transcriptBody("second"))
	testcheck.NoError(t, model.Replace(following.ID(), transcriptBody("changed")))
	model.DiscardBefore(head.ID())
	if draws != 1 || model.PublicationError() != nil {
		t.Fatalf("unchanged head drew %d times, refusal %v", draws, model.PublicationError())
	}
	testcheck.NoError(t, model.Replace(head.ID(), text.NewBlock(text.BlockConfig{})))
	if head.Body() != nil || model.ItemAt(0) != following || model.PublicationError() != nil {
		t.Fatal("new head body did not release its old refusal")
	}
}
