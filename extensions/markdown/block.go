package markdown

import (
	"context"
	"sort"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/persistent"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Block is an immutable block of a document. It can be kept and drawn without its
// [Snapshot].
type Block struct {
	body   blockBody
	prefix blockPrefix

	blankBefore bool
}

// HeightForWidth does not count the blank row of [Block.BlankBefore].
func (b Block) HeightForWidth(width int) int {
	placed, _, _ := b.prepareLayout(context.Background(), width, nil)
	return placed.height
}

func (b Block) Draw(v grid.View) {
	if v.Empty() {
		return
	}
	width, _ := v.Size()
	placed, _, _ := b.prepareLayout(context.Background(), width, nil)
	placed.draw(v)
}

// Rows leaves markers, quotation bars and dividers out of the text. The offset of a row
// counts them.
func (b Block) Rows(width int) []text.Row {
	ctx := context.Background()
	placed, _, _ := b.prepareLayout(ctx, width, nil)
	var rows persistent.Builder[text.Row]
	_ = placed.project(ctx, 0, &rows) // Only cancellation can fail.
	return ownedRows(rows.Sequence())
}

// BlankBefore reports whether a blank row belongs above the block unless it is the first
// one.
func (b Block) BlankBefore() bool { return b.blankBefore }

// blockLayout is a block at one width. The body starts at column left, and the quotation
// bars are in the columns before it.
type blockLayout struct {
	body        placedBody
	left, width int
	height      int
	prefix      blockPrefix
	quotation   *prefixMark
}

func (b Block) prepareLayout(ctx context.Context, width int, prior *blockLayout) (blockLayout, int, error) {
	if width <= 0 || b.body == nil {
		return blockLayout{}, 0, nil
	}
	// Deep nesting can use up the width, so keep one column for the content.
	left := min(b.prefix.indent, width-1)
	room := width - left
	var earlier placedBody
	if prior != nil && prior.left == left && prior.width == room {
		earlier = prior.body
	}
	body, kept, err := b.body.layout(ctx, room, earlier)
	if err != nil {
		return blockLayout{}, 0, err
	}
	return blockLayout{body: body, left: left, width: room, height: body.height(), prefix: b.prefix, quotation: b.quotation()}, kept, nil
}

// quotation returns the bars of the innermost quotation around the block. A list item draws
// them itself, beside its marker.
func (b Block) quotation() *prefixMark {
	if item, ok := b.body.(*listItem); ok {
		return item.prefix.rails
	}
	return b.prefix.rails
}

// blockBody can be laid out at a width. prior is the earlier layout of the same block at
// that width, if there is one, and kept is the number of leading rows that are still the
// same.
type blockBody interface {
	layout(ctx context.Context, width int, prior placedBody) (body placedBody, kept int, err error)
}

// placedBody is a body at one width. project appends its rows from index from on, shifted
// by left. Their spans are shared and must not be changed.
type placedBody interface {
	height() int
	draw(v grid.View)
	project(ctx context.Context, from, left int, rows *persistent.Builder[text.Row]) error
}

type textBody []text.Line

func (b textBody) layout(_ context.Context, width int, _ placedBody) (placedBody, int, error) {
	var rows wrappedRows
	for _, line := range b {
		if wrapped := line.Wrap(width); rows == nil {
			rows = wrapped
		} else {
			rows = append(rows, wrapped...)
		}
	}
	return rows, 0, nil
}

type wrappedRows []text.Wrapped

func (r wrappedRows) height() int { return len(r) }

func (r wrappedRows) draw(v grid.View) {
	visible := v.Visible()
	for y := max(0, visible.Min.Y); y < min(len(r), visible.Max.Y); y++ {
		r[y].Draw(v, 0, y)
	}
}

func (r wrappedRows) project(_ context.Context, from, left int, rows *persistent.Builder[text.Row]) error {
	for _, row := range r[from:] {
		rows.Append(text.Row{Content: row.Line, Offset: left, Joined: row.Joined, Gap: row.Gap})
	}
	return nil
}

type embeddedBody struct{ child grid.Drawable }

func (b embeddedBody) layout(_ context.Context, width int, _ placedBody) (placedBody, int, error) {
	return placedEmbedded{child: b.child, width: width, rows: max(0, b.child.HeightForWidth(width))}, 0, nil
}

type placedEmbedded struct {
	child       grid.Drawable
	width, rows int
}

func (p placedEmbedded) height() int { return p.rows }

func (p placedEmbedded) draw(v grid.View) { p.child.Draw(v) }

func (p placedEmbedded) project(_ context.Context, from, left int, rows *persistent.Builder[text.Row]) error {
	for _, row := range text.ProjectedRows(p.child, p.width, p.rows)[from:] {
		row.Offset = layout.Translate(row.Offset, left)
		rows.Append(row)
	}
	return nil
}

// codeBody is the source of code or mathematics that no extension draws. Mathematics is
// clipped, because wrapping would tear a formula apart.
type codeBody struct {
	lines persistent.Sequence[text.Line]
	wrap  bool
	kept  int // lines kept from the previous render
}

func (b codeBody) layout(_ context.Context, width int, earlier placedBody) (placedBody, int, error) {
	rows := new(persistent.Builder[codeRow])
	from, kept := 0, 0
	if old, ok := earlier.(placedCode); ok && b.kept > 0 {
		kept = sort.Search(old.rows.Len(), func(i int) bool { return old.rows.At(i).line >= b.kept })
		rows, from = old.rows.Keep(kept), b.kept
	}
	for index, line := range b.lines.From(from) {
		if !b.wrap {
			rows.Append(codeRow{Line: line.Truncate(width, ""), line: index})
			continue
		}
		for _, row := range line.Wrap(width) {
			rows.Append(codeRow{Wrapped: row, line: index})
		}
	}
	return placedCode{rows: rows.Sequence()}, kept, nil
}

type placedCode struct{ rows persistent.Sequence[codeRow] }

// codeRow is a wrapped row and the zero-based number of its source line.
type codeRow struct {
	text.Wrapped
	line int
}

func (p placedCode) height() int { return p.rows.Len() }

func (p placedCode) draw(v grid.View) {
	visible := v.Visible()
	for y := max(0, visible.Min.Y); y < min(p.rows.Len(), visible.Max.Y); y++ {
		p.rows.At(y).Draw(v, 0, y)
	}
}

func (p placedCode) project(_ context.Context, from, left int, rows *persistent.Builder[text.Row]) error {
	for _, row := range p.rows.From(from) {
		rows.Append(text.Row{Content: row.Line, Offset: left, SourceLine: row.line + 1, Joined: row.Joined, Gap: row.Gap})
	}
	return nil
}

// ruleBody is a thematic break.
type ruleBody struct{ glyph text.Span }

func (b ruleBody) layout(context.Context, int, placedBody) (placedBody, int, error) { return b, 0, nil }

func (ruleBody) height() int { return 1 }

func (b ruleBody) draw(v grid.View) { text.Line{b.glyph}.Tile(v, 0) }

func (ruleBody) project(_ context.Context, _, left int, rows *persistent.Builder[text.Row]) error {
	rows.Append(text.Row{Offset: left})
	return nil
}

// blockPrefix is the space before a block and the quotation bars in it. Nested blocks share
// the bars.
type blockPrefix struct {
	indent int
	rails  *prefixMark
}

type prefixMark struct {
	column int
	span   text.Span
	next   *prefixMark
}

func (m *prefixMark) draw(v grid.View, y int) {
	for ; m != nil; m = m.next {
		text.Line{m.span}.Draw(v, m.column, y)
	}
}

func (p blockLayout) draw(v grid.View) {
	if p.body == nil {
		return
	}
	p.body.draw(v.Sub(grid.Area(p.left, 0, p.width, p.height)))
	visible := v.Visible()
	inset := v.Sub(grid.Area(0, 0, p.left, p.height))
	for y := max(0, visible.Min.Y); y < min(p.height, visible.Max.Y); y++ {
		p.prefix.rails.draw(inset, y)
	}
}

func (p blockLayout) project(ctx context.Context, from int, rows *persistent.Builder[text.Row]) error {
	if p.body == nil {
		return nil
	}
	return p.body.project(ctx, from, p.left, rows)
}

var _ grid.Drawable = Block{}
