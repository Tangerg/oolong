package base_test

import (
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestEditorPasteFeedbackHasItsOwnNoneditableRow(t *testing.T) {
	problem := errors.New("clipboard unavailable")
	transport := &queuedClipboard{}
	editor := base.NewEditor(base.EditorConfig{Initial: "abc", MaxRows: 1, Clipboard: transport})
	root := semanticOwner(t, editor.Element())
	editor.Do(base.Paste)
	transport.receivers[0]("", problem)
	if height := editor.HeightForWidth(40); height != 2 {
		t.Fatalf("height = %d, want content cap plus feedback", height)
	}
	surface := grid.NewSurface(40, 2)
	frame, err := root.Prepare(surface.View())
	testcheck.NoError(t, err)
	frame.Commit(1)
	if !slices.Equal(surface.Rows(), []string{"abc", problem.Error()}) {
		t.Fatalf("editor feedback rows = %q", surface.Rows())
	}
	line, offset := editor.Cursor().Line, editor.Cursor().Byte
	if root.Handle(input.Mouse{Pos: image.Pt(1, 1), Action: input.MouseDown, Button: input.ButtonLeft}) {
		t.Fatal("feedback row accepted editor input")
	}
	if afterLine, afterOffset := editor.Cursor().Line, editor.Cursor().Byte; afterLine != line || afterOffset != offset {
		t.Fatal("feedback click changed the caret")
	}
	node := observedNode(t, root, editor.Element())
	if !node.State.Has(scene.StateInvalid) || node.Description != problem.Error() || node.Value != "abc" {
		t.Fatalf("editor feedback = %+v", node.Semantic)
	}
}

func observedNode(t *testing.T, root *scene.Root, element scene.Element) scene.SemanticNode {
	t.Helper()
	observation, err := root.Observe(scene.Query{})
	testcheck.NoError(t, err)
	for _, node := range observation.Nodes {
		if node.Target == element.Target() {
			return node
		}
	}
	t.Fatalf("element %v absent from observation", element.Target())
	return scene.SemanticNode{}
}
