package base

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

// The presented layout follows edits by re-wrapping only the lines they changed.
// After any edit, undo or redo it must be exactly the layout of the current text.
func TestPresentedEditorLayoutIsTheLayoutOfItsText(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // reproducibility is the point
	fragments := []string{"a", "word ", "\n", "界", "é", "\t", "\n\nx", "long-unbroken-token "}
	editor := NewEditor(EditorConfig{})
	editor.SetText("first line\nsecond line that wraps\n\nlast")
	mounted := scenetest.For(t).Mount(editor)
	surface := grid.NewSurface(12, 6)
	for step := range 400 {
		switch random.IntN(9) {
		case 0, 1:
			editor.Insert(fragments[random.IntN(len(fragments))])
		case 2:
			editor.Newline()
		case 3:
			editor.DeleteBack()
		case 4:
			editor.Undo()
		case 5:
			editor.Redo()
		case 6:
			editor.SetCursor(text.Position{Line: random.IntN(8), Byte: random.IntN(12)})
		case 7:
			editor.SelectAll()
			if random.IntN(4) == 0 {
				editor.DeleteSelection()
			}
		case 8:
			editor.InsertElement(ElementSpec{SpaceAfter: true, Kind: 1, Text: "note"})
		}
		mounted.Draw(surface.View())
		got := editor.layout
		if got.Revision() != editor.Revision() {
			t.Fatalf("step %d: layout revision %d, document revision %d", step, got.Revision(), editor.Revision())
		}
		want := text.NewLayout(text.LayoutConfig{Lines: editorLines(editor.Session().lines), Width: got.Width(), ReserveCaret: true})
		if !slices.EqualFunc(got.Rows(), want.Rows(), func(a, b text.LayoutRow) bool {
			return a.Line == b.Line && a.From == b.From && a.To == b.To && a.Joined == b.Joined && slices.Equal(a.Content, b.Content)
		}) {
			t.Fatalf("step %d: presented rows %+v, want %+v for %q", step, got.Rows(), want.Rows(), editor.Text())
		}
	}
}
