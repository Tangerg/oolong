package text

import (
	"sync"

	"github.com/Tangerg/oolong/ui/core/grid"
)

type BlockConfig struct {
	Lines []Line
	Wrap  bool
}

// Block is immutable styled text with one rule for wrapping or clipping. The zero value is
// empty.
type Block struct {
	lines []Line
	wrap  bool
	cache *blockCache
}

// NewBlock copies the lines and their strings.
func NewBlock(cfg BlockConfig) *Block {
	return &Block{lines: CloneLines(cfg.Lines), wrap: cfg.Wrap, cache: &blockCache{}}
}

// Keeping only one width bounds memory during a resize. Finished rows never change, so a
// concurrent draw can go on with those of another width.
type blockCache struct {
	mu    sync.Mutex
	width int
	rows  []Row
}

func (b *Block) physical(width int) []Row {
	if width <= 0 || len(b.lines) == 0 {
		return nil
	}
	b.cache.mu.Lock()
	defer b.cache.mu.Unlock()
	if b.cache.width == width {
		return b.cache.rows
	}
	rows := make([]Row, 0, len(b.lines))
	var scratch []Wrapped
	for index, line := range b.lines {
		if !b.wrap {
			rows = append(rows, Row{Content: line.Truncate(width, ""), SourceLine: index + 1})
			continue
		}
		if line.fitsUnchanged(width) && !line[0].BreakBefore && line[0].Text != "" {
			rows = append(rows, Row{Content: line, SourceLine: index + 1})
			continue
		}
		scratch, _ = line.wrapInto(width, 0, scratch[:0])
		for _, wrapped := range scratch {
			rows = append(rows, Row{Content: wrapped.Line, Joined: wrapped.Joined, Gap: wrapped.Gap, SourceLine: index + 1})
		}
	}
	b.cache.width, b.cache.rows = width, rows
	return rows
}

// HeightForWidth returns the rows Draw needs, which are none for a width that is not
// positive.
func (b *Block) HeightForWidth(width int) int {
	if width <= 0 {
		return 0
	}
	if !b.wrap {
		return len(b.lines)
	}
	return len(b.physical(width))
}

func (b *Block) Draw(view grid.View) {
	visible := view.Visible()
	if visible.Empty() {
		return
	}
	width, _ := view.Size()
	rows := b.physical(width)
	for y := visible.Min.Y; y < min(len(rows), visible.Max.Y); y++ {
		rows[y].Content.Draw(view, 0, y)
	}
}

// Rows returns the rows that Draw shows, for selection and search.
func (b *Block) Rows(width int) []Row {
	if width <= 0 {
		return nil
	}
	// The strings belong to the block. A caller can change only the slices.
	physical := b.physical(width)
	rows := make([]Row, len(physical))
	for i, row := range physical {
		row.Content = append(Line(nil), row.Content...)
		rows[i] = row
	}
	return rows
}
