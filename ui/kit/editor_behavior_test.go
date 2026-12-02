package kit_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/kit"
)

// The skin's controller is the one base.NewEditor builds from Behavior, so every
// behavior setting, including ones added later, starts as it would without a skin.
func TestEditorBehaviorIsTheBaseEditorConfiguration(t *testing.T) {
	behavior := base.EditorConfig{
		Initial: "secret", Mask: "*", MaxRows: 2, Placeholder: "type",
		Keys: base.DefaultEditorKeys(), CursorStyle: grid.CursorStyle{Shape: grid.CursorBar},
	}
	skinned := kit.NewEditor(kit.EditorConfig{Behavior: behavior, Theme: kit.Dark()}).Controller()
	plain := base.NewEditor(behavior)
	if skinned.Text() != plain.Text() || skinned.Mask() != plain.Mask() || skinned.SingleLine() != plain.SingleLine() ||
		skinned.MaxRows() != plain.MaxRows() || skinned.Placeholder() != plain.Placeholder() ||
		skinned.Keys() != plain.Keys() || skinned.CursorStyle() != plain.CursorStyle() || skinned.Revision() != plain.Revision() {
		t.Fatal("the skin configured its controller differently from base.NewEditor")
	}
	skinned.Undo()
	if skinned.Text() != "secret" {
		t.Fatal("the initial text was undoable")
	}
}
