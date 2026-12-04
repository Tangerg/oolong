package scene_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestAttachmentHistorySurvivesEveryCompletedLifetime(t *testing.T) {
	var absent scene.Element
	element := scene.NewElement(scene.ElementConfig{})
	if absent.HasBeenAttached() || element.HasBeenAttached() {
		t.Fatal("an unmounted element reported an attachment history")
	}
	for range 2 {
		root, err := scene.NewRoot(scene.RootConfig{Element: element})
		testcheck.NoError(t, err)
		if !element.HasBeenAttached() || !element.Alive() {
			t.Fatal("current attachment is missing from history")
		}
		root.Close()
		if !element.HasBeenAttached() || element.Alive() {
			t.Fatal("detachment erased attachment history or retained liveness")
		}
	}
}
