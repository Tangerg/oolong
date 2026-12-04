package kit_test

import (
	"errors"
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestTranscriptRetainsNativeImagesThatScrollbackCannotOwn(t *testing.T) {
	publisher, err := publication.New(publication.Config{Viewport: grid.NewSurface(20, 0)})
	testcheck.NoError(t, err)
	skin, root := transcriptSkin(t, kit.TranscriptConfig{Behavior: base.TranscriptConfig{Publisher: publisher}})
	model := skin.Controller()
	t.Cleanup(model.Close)
	first, err := model.Add(&said{rows: []string{"accepted"}})
	testcheck.NoError(t, err)
	native, err := model.Add(kit.Image{Of: new(graphics.ImageOwner).Bind(graphics.Image{ID: 1, Size: image.Pt(20, 20)}), Cell: image.Pt(10, 10)})
	testcheck.NoError(t, err)
	last, err := model.Add(&said{rows: []string{"retained suffix"}})
	testcheck.NoError(t, err)
	if first.State() != base.ContentRetired || native.State() != base.ContentRetained || last.State() != base.ContentRetained || model.Len() != 2 {
		t.Fatal("unsupported image or its suffix transferred without a scrollback owner")
	}
	if _, published := native.Receipt(); published || !errors.Is(native.Err(), errors.ErrUnsupported) {
		t.Fatalf("native publication error=%v published=%v", native.Err(), published)
	}
	publisher.Commit(publisher.Prepare(), 1)
	publisher.Written(1)
	publisher.FlushNotifications()
	if items, _ := publisher.Pending(); items != 0 || model.Len() != 2 || model.FirstBlock() != native.ID() {
		t.Fatal("capacity progress let the suffix overtake unsupported content")
	}
	surface := transcriptPaint(t, root, 20, 3, 1)
	if row := surface.Rows()[2]; row != "retained suffix" {
		t.Fatalf("unsupported native content lost the live suffix: %q", row)
	}
}
