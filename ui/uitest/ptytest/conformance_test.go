package ptytest_test

import (
	"bytes"
	"image"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

var atoms = []string{"a", "b", "z", " ", "0", "界", "안", "é", "🇯🇵", "👩‍👩‍👦", "\t"}

var styles = []grid.Style{
	{},
	{Attr: grid.Bold},
	{FG: grid.RGBColor(0x80, 0, 0)},
	{BG: grid.RGBColor(0, 0x40, 0x80), Attr: grid.Underline},
}

type picture struct {
	rows   []string
	cursor grid.Cursor
}

func (p picture) draw(view grid.View) {
	for y, row := range p.rows {
		x := 0
		for cluster := range strings.SplitSeq(row, "\x00") {
			if cluster == "" {
				continue
			}
			style := styles[len(cluster)%len(styles)]
			x += max(view.Text(x, y, cluster, style), grid.ClusterWidth(cluster))
		}
	}
	if p.cursor.Visible {
		view.PlaceCursor(p.cursor.Pos.X, p.cursor.Pos.Y, p.cursor.Style)
	}
}

func (p picture) next(random *rand.Rand, cols, rows int) picture {
	out := picture{rows: slices.Clone(p.rows), cursor: p.cursor}
	switch random.IntN(6) {
	case 0, 1:
		// Only rows that move as a block make the renderer scroll.
		by := 1 + random.IntN(3)
		out.rows = append(out.rows[min(by, len(out.rows)):], freshRows(random, by, cols)...)
	case 2:
		by := 1 + random.IntN(3)
		out.rows = append(freshRows(random, by, cols), out.rows[:max(len(out.rows)-by, 0)]...)
	case 3:
		out.rows[random.IntN(len(out.rows))] = freshRows(random, 1, cols)[0]
	case 4:
		out.rows[random.IntN(len(out.rows))] = ""
	default:
		out.rows = freshRows(random, rows, cols)
	}
	out.cursor = grid.Cursor{
		Visible: random.IntN(3) > 0,
		Pos:     image.Pt(random.IntN(cols), random.IntN(rows)),
	}
	return out
}

func freshRows(random *rand.Rand, n, cols int) []string {
	out := make([]string, n)
	for i := range out {
		var row strings.Builder
		for width := 0; width < cols; {
			atom := atoms[random.IntN(len(atoms))]
			row.WriteString(atom)
			row.WriteString("\x00")
			width += max(grid.ClusterWidth(atom), 1)
		}
		out[i] = row.String()
	}
	return out
}

func shownAfter(t *testing.T, cols, rows int, pictures []picture) ([]string, bool) {
	t.Helper()
	renderer := grid.NewScreen(cols, rows)
	model, err := ptytest.NewScreen(ptytest.Size{Cols: cols, Rows: rows})
	testcheck.NoError(t, err)
	var frame bytes.Buffer
	scrolled := false
	for i, p := range pictures {
		frame.Reset()
		p.draw(renderer.Frame())
		if err := renderer.Flush(&frame); err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if err := model.Apply(frame.Bytes()); err != nil {
			t.Fatalf("frame %d: the terminal could not apply it: %v", i, err)
		}
		scrolled = scrolled || asksToScroll(t, frame.Bytes())
	}
	testcheck.NoError(t, model.Flush())
	return slices.Clone(model.Rows()), scrolled
}

func asksToScroll(t *testing.T, frame []byte) bool {
	t.Helper()
	var scanner ansi.Scanner
	found := false
	err := scanner.Feed(string(frame), func(piece ansi.Piece) error {
		if piece.Kind == ansi.Control && (piece.Final == 'S' || piece.Final == 'T') {
			found = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("reading the frame back: %v", err)
	}
	return found
}

func TestARendererSaysTheSameThingHoweverManyFramesItTook(t *testing.T) {
	const cols, rows = 14, 6
	scrolledSomewhere := false
	for run := range 80 {
		random := rand.New(rand.NewPCG(uint64(run), 0x6f6f6c6f6e67)) //nolint:gosec // reproducible fixtures
		sequence := []picture{{rows: freshRows(random, rows, cols)}}
		for range 6 {
			sequence = append(sequence, sequence[len(sequence)-1].next(random, cols, rows))
		}
		last := sequence[len(sequence)-1]

		incremental, scrolled := shownAfter(t, cols, rows, sequence)
		whole, _ := shownAfter(t, cols, rows, []picture{last})
		scrolledSomewhere = scrolledSomewhere || scrolled
		if !slices.Equal(incremental, whole) {
			t.Fatalf("run %d: after %d frames the terminal shows\n%s\nand after the last one alone\n%s",
				run, len(sequence), strings.Join(incremental, "\n"), strings.Join(whole, "\n"))
		}
	}
	if !scrolledSomewhere {
		t.Fatal("no frame asked the terminal to scroll, so this never reached the answer it is about")
	}
}

func TestAFullRepaintSaysWhatTheDiffAlreadySaid(t *testing.T) {
	const cols, rows = 14, 6
	for run := range 80 {
		random := rand.New(rand.NewPCG(uint64(run), 0x72657061696e74)) //nolint:gosec // reproducible fixtures
		renderer := grid.NewScreen(cols, rows)
		model, err := ptytest.NewScreen(ptytest.Size{Cols: cols, Rows: rows})
		testcheck.NoError(t, err)
		apply := func(p picture) {
			t.Helper()
			var frame bytes.Buffer
			p.draw(renderer.Frame())
			testcheck.NoError(t, renderer.Flush(&frame))
			testcheck.NoError(t, model.Apply(frame.Bytes()))
			testcheck.NoError(t, model.Flush())
		}

		current := picture{rows: freshRows(random, rows, cols)}
		apply(current)
		current = current.next(random, cols, rows)
		apply(current)
		diffed := slices.Clone(model.Rows())

		renderer.Invalidate()
		apply(current)
		if got := model.Rows(); !slices.Equal(got, diffed) {
			t.Fatalf("run %d: repainting changed what the terminal shows:\n%s\nwas\n%s",
				run, strings.Join(got, "\n"), strings.Join(diffed, "\n"))
		}
	}
}

func TestAnInlineBlockRedrawnFromNothingLooksTheSame(t *testing.T) {
	const cols, rows = 14, 8
	for run := range 60 {
		random := rand.New(rand.NewPCG(uint64(run), 0x696e6c696e65)) //nolint:gosec // reproducible fixtures
		renderer := grid.NewInline(cols, rows)
		model, err := ptytest.NewScreen(ptytest.Size{Cols: cols, Rows: rows})
		testcheck.NoError(t, err)
		flush := func(contents ...grid.Frozen) {
			t.Helper()
			var frame bytes.Buffer
			testcheck.NoError(t, renderer.Flush(&frame, contents...))
			testcheck.NoError(t, model.Apply(frame.Bytes()))
			testcheck.NoError(t, model.Flush())
		}

		var block picture
		for range 5 {
			block = picture{rows: freshRows(random, 1+random.IntN(3), cols)}
			var contents []grid.Frozen
			if random.IntN(3) == 0 {
				contents = append(contents, captureInlineRows(t, cols, printed{rows: freshRows(random, 1, cols)}))
			}
			block.draw(renderer.Frame())
			flush(contents...)
		}
		relative := slices.Clone(model.Rows())

		renderer.Invalidate()
		block.draw(renderer.Frame())
		flush()
		if got := model.Rows(); !slices.Equal(got, relative) {
			t.Fatalf("run %d: repainting the block changed the screen:\n%s\nwas\n%s",
				run, strings.Join(got, "\n"), strings.Join(relative, "\n"))
		}
	}
}

type printed struct{ rows []string }

func (p printed) HeightForWidth(int) int { return len(p.rows) }

func (p printed) Draw(view grid.View) { picture{rows: p.rows}.draw(view) }
