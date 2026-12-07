package base_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestFailedPreparationDoesNotStrandAnAllowedPublicationPrefix(t *testing.T) {
	for _, publishPartial := range []bool{false, true} {
		publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0)})
		testcheck.NoError(t, err)
		transcript := transcriptModel(t, base.TranscriptConfig{Publisher: publisher, PublishPartial: publishPartial})
		document := transcriptDocument(t)
		item, addErr := transcript.AddDocument(document)
		testcheck.NoError(t, addErr)
		failure := errors.New("final renderer failed")
		testcheck.NoError(t, document.End(nil))
		prepared := document.Snapshot().Prepare(t.Context(), func(context.Context, string, grid.Drawable) (grid.Drawable, error) { return nil, failure })
		testcheck.NoError(t, document.Accept(prepared))
		if document.Current().State != content.Failed || !errors.Is(item.Err(), failure) {
			t.Fatal("retention changed or lost the failed source outcome")
		}
		next := transcriptAdd(t, transcript, transcriptBody("diagnostic and next reply"))
		if (item.State() == base.ContentRetired) != publishPartial || (next.State() == base.ContentRetired) != publishPartial {
			t.Fatalf("publishPartial=%t: failed=%v next=%v", publishPartial, item.State(), next.State())
		}
		if publishPartial && (admitted(t, item).State != publication.Written || admitted(t, next).ID <= admitted(t, item).ID) {
			t.Fatal("empty failed capture did not preserve publication order")
		}
		transcript.Close()
	}
}
