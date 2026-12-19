package base_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// An edit in one view used to reveal every other view's caret, taking a reader
// who had scrolled away back to wherever their caret had been left.
func TestAPeerEditKeepsAnotherReadersScroll(t *testing.T) {
	scenes := scenetest.For(t)
	session := base.NewEditSession(base.EditSessionConfig{Initial: strings.Repeat("line\n", 200)})
	writer := base.NewEditor(base.EditorConfig{Session: session})
	reader := base.NewEditor(base.EditorConfig{Session: session})
	reader.SetCursor(text.Position{Line: 199})
	scenes.Paint(20, 5, reader)
	reader.Scroll().ToTop()
	scenes.Paint(20, 5, reader)
	if reader.Scroll().Offset() != 0 {
		t.Fatalf("fixture offset = %d", reader.Scroll().Offset())
	}
	writer.SetCursor(text.Position{})
	writer.InsertRune('x')
	scenes.Paint(20, 5, reader)
	if got := reader.Scroll().Offset(); got != 0 {
		t.Fatalf("another view's edit scrolled the reader to %d", got)
	}
}

func TestPeerEditsOnlyRefineAnUnconsumedCursorReveal(t *testing.T) {
	for _, mode := range []string{"pending", "committed", "aborted"} {
		t.Run(mode, func(t *testing.T) {
			scenes := scenetest.For(t)
			session := base.NewEditSession(base.EditSessionConfig{Initial: strings.Repeat("line\n", 30)})
			writer := base.NewEditor(base.EditorConfig{Session: session})
			reader := base.NewEditor(base.EditorConfig{Session: session})
			scenes.Paint(20, 3, reader)
			reader.SetCursor(text.Position{Line: 10})
			switch mode {
			case "committed":
				scenes.Paint(20, 3, reader)
			case "aborted":
				prepared, err := scenes.Mount(reader).Prepare(grid.NewSurface(20, 3).View())
				testcheck.NoError(t, err)
				prepared.Abort()
			}
			before := reader.Scroll().Offset()
			writer.Insert("added\n")
			want := before
			if mode != "committed" {
				want++
			}
			if got := reader.Scroll().Offset(); got != want {
				t.Fatalf("peer edit changed offset %d to %d, want %d", before, got, want)
			}
			scenes.Paint(20, 3, reader)
			if got := reader.Scroll().Offset(); got != want {
				t.Fatalf("peer edit's frame offset = %d, want %d", got, want)
			}
		})
	}
}
