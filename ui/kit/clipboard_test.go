package kit_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/kit"
)

type inputClipboard struct{ receive func(string, error) }

func (*inputClipboard) Copy(string) error { return errors.ErrUnsupported }

func (c *inputClipboard) Read(_ context.Context, receive func(string, error)) error {
	c.receive = receive
	return nil
}

func TestPasteFailureIsVisibleThroughTheEditorSkin(t *testing.T) {
	transport := &inputClipboard{}
	editor := kit.NewEditor(kit.EditorConfig{Behavior: base.EditorConfig{Initial: "draft", Clipboard: transport, MaxRows: 1}})
	root, err := scene.NewRoot(scene.RootConfig{Element: editor.Element()})
	testcheck.NoError(t, err)
	t.Cleanup(root.Close)
	problem := errors.New("clipboard unavailable")
	editor.Controller().Do(base.Paste)
	transport.receive("", problem)
	if height := editor.HeightForWidth(40); height != 2 {
		t.Fatalf("measured rows = %d, want value and feedback", height)
	}
	surface := grid.NewSurface(40, 2)
	frame, err := root.Prepare(surface.View())
	testcheck.NoError(t, err)
	frame.Commit(1)
	if !strings.Contains(strings.Join(surface.Rows(), "\n"), problem.Error()) {
		t.Fatalf("the skin lost the feedback: %q", surface.Rows())
	}
}
