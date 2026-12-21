package text

import (
	"sync"

	"github.com/Tangerg/oolong/ui/core/grid"
)

type BlockConfig struct {
	Lines []Line
	Wrap  bool
}

// Block is passive styled text. Construction owns its lines; measurement,
// drawing and text projection share the same wrap or clip rule. Its zero value
// is explicit empty content.
type Block struct {
	lines []Line
	wrap  bool
	cache *blockCache
}

// NewBlock copies the source, including strings retained by spans.
func NewBlock(cfg BlockConfig) *Block {
	return &Block{lines: CloneLines(cfg.Lines), wrap: cfg.Wrap, cache: &blockCache{}}
}

// A single width projection bounds retention during resize. Published rows are
// immutable, so concurrent draws can keep using the previous projection.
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
		// The block owns this span. Expansion would only copy it.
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

// HeightForWidth reports physical rows, with no rows at nonpositive widths.
// Clipping changes the contents of a source line but never its row count.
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

// Rows projects the same physical lines used by Draw for selection and search.
func (b *Block) Rows(width int) []Row {
	if width <= 0 {
		return nil
	}
	// Construction detached the strings from the producer. Only the row
	// and span slices can be mutated by the caller.
	physical := b.physical(width)
	rows := make([]Row, len(physical))
	for i, row := range physical {
		row.Content = append(Line(nil), row.Content...)
		rows[i] = row
	}
	return rows
}
