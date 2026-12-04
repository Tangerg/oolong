package kit_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
)

func TestTextIsMeasuredTheSameWayItIsDrawn(t *testing.T) {
	// The one invariant the whole layer rests on: a widget that measured text one
	// way and drew it another would misalign everything beside it.
	for _, s := range []string{"abc", "中文", "a中b", "é", "tab\there"} {
		width := text.Width(s)
		rows := gridtest.Paint(width+3, 1, func(v grid.View) { v.Text(0, 0, s, grid.Style{}) })
		if got := strings.TrimRight(rows[0], "."); len([]rune(got)) == 0 {
			t.Fatalf("%q drew nothing", s)
		}
		if tail := rows[0][len(rows[0])-3:]; tail != "..." {
			t.Fatalf("%q measured %d columns but drew past them: %q", s, width, rows[0])
		}
	}
}
