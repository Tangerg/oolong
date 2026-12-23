package base_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
)

// A frame continues the placements of the committed one. Whatever changed since
// then, in any order and across refused frames, it must read like a new layout.
func TestTranscriptFramesAfterAnyChangesMatchAFreshLayout(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // reproducibility is the point
	body := func() string {
		// The narrow width wraps between words, which consumes the space.
		words := strings.Join(slices.Repeat([]string{"abcdefg"}, random.IntN(4)), " ")
		return words + strings.Repeat("\nline", random.IntN(3)) + strings.Repeat("\n", random.IntN(2))
	}
	m := transcriptModel(t, base.TranscriptConfig{MaxItems: 1 << 10})
	root := transcriptScene(t, m)
	var want []string
	columns := 7
	for step := range 400 {
		for range random.IntN(4) {
			first := m.FirstBlock()
			switch at := random.IntN(len(want) + 1); {
			case at == len(want) || len(want) < 40:
				want = append(want, body())
				transcriptAdd(t, m, transcriptBody(want[len(want)-1]))
			case random.IntN(20) == 0:
				at = min(at, 3)
				m.DiscardBefore(first + base.BlockID(at)) //nolint:gosec // G115: an index is never negative.
				want = slices.Delete(want, 0, at)
			default:
				want[at] = body()
				if err := m.Replace(first+base.BlockID(at), transcriptBody(want[at])); err != nil { //nolint:gosec // G115: an index is never negative.
					t.Fatal(err)
				}
			}
		}
		if random.IntN(10) == 0 {
			columns = 27 - columns
		}
		if random.IntN(3) == 0 {
			refused, err := root.Prepare(grid.NewSurface(columns, 5).View())
			if err != nil {
				t.Fatal(err)
			}
			refused.Abort()
			continue
		}
		transcriptCommit(t, root, columns, 5, uint64(step+1))
		l := m.Layout()
		fresh := transcriptModel(t, base.TranscriptConfig{MaxItems: 1 << 10})
		for _, body := range want {
			transcriptAdd(t, fresh, transcriptBody(body))
		}
		transcriptCommit(t, transcriptScene(t, fresh), columns, 5, 1)
		expected := fresh.Layout()
		if l.Height() != expected.Height() || l.Text() != strings.Join(want, "\n") {
			t.Fatalf("step %d: %d rows read %q, want %d rows of %q", step, l.Height(), l.Text(), expected.Height(), strings.Join(want, "\n"))
		}
		for i := range want {
			top, height, _ := l.Extent(l.FirstBlock() + base.BlockID(i))
			wantTop, wantHeight, _ := expected.Extent(expected.FirstBlock() + base.BlockID(i))
			if top-l.StartRow() != wantTop || height != wantHeight {
				t.Fatalf("step %d: block %d at %d+%d, want %d+%d", step, i, top-l.StartRow(), height, wantTop, wantHeight)
			}
		}
	}
}

// A reader keeps the block row at the top of the viewport while an earlier block
// grows or wraps, whether or not the block has text or is itself revised.
func TestReaderKeepsABlockRowWhileContentGrows(t *testing.T) {
	const lines = "0\n1\n2\n3\n4\n5"
	for name, tc := range map[string]struct{ shown, revised grid.Drawable }{
		"text":         {shown: transcriptBody(lines)},
		"revised text": {shown: transcriptBody(lines), revised: transcriptBody(lines + "\n6")},
		"no text":      {shown: &plain{lines: 6}},
		"shortened":    {shown: transcriptBody(lines), revised: transcriptBody("0\n1")},
	} {
		for _, width := range []int{10, 5} {
			m := transcriptModel(t, base.TranscriptConfig{})
			growing := transcriptAdd(t, m, transcriptBody("a"))
			read := transcriptAdd(t, m, tc.shown)
			transcriptAdd(t, m, transcriptBody(lines))
			root := transcriptScene(t, m)
			m.Scroll().ToTop()
			transcriptCommit(t, root, 10, 3, 1)
			m.Scroll().By(3)
			transcriptCommit(t, root, 10, 3, 2)
			if err := m.Replace(growing.ID(), transcriptBody("a aaaa\nb\nc")); err != nil {
				t.Fatal(err)
			}
			if tc.revised != nil {
				if err := m.Replace(read.ID(), tc.revised); err != nil {
					t.Fatal(err)
				}
			}
			transcriptCommit(t, root, width, 3, 3)
			l := m.Layout()
			if id, row, ok := l.At(l.StartRow() + m.Scroll().Offset()); !ok || id != read.ID() || row != min(2, read.Body().HeightForWidth(width)-1) {
				t.Errorf("%s at width %d: reader moved to row %d of block %d", name, width, row, id)
			}
		}
	}
}
