package markdown

import (
	"context"
	"sort"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Block defers layout to the final width because tables may need records and dividers
// may need to stretch. Blocks and their retained extension content remain immutable
// so copies can be measured, drawn and selected independently.
type Block struct {
	body   blockBody
	prefix blockPrefix

	blankBefore bool
}

// HeightForWidth excludes inter-block spacing because only the composer knows
// whether another block precedes this one.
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

// Rows preserves marker, quotation-rail and divider geometry separately because
// those cells affect selection offsets without becoming searchable content.
func (b Block) Rows(width int) []text.Row {
	ctx := context.Background()
	placed, _, _ := b.prepareLayout(ctx, width, nil)
	rows, _ := placed.project(ctx, 0, ownedRows)
	return rows
}

// BlankBefore leaves spacing to the composer because only it knows whether a
// preceding block exists; a block cannot declare itself the first visible block.
func (b Block) BlankBefore() bool { return b.blankBefore }

// blockLayout is a block placed at one width: its body in the column right of
// the block's inset, and the quotation rails in that inset on every row.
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
	// Even a deeply nested block needs a content column. Clip its furniture to
	// the same inset used for drawing, wrapping and semantic row offsets.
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

// quotation is the innermost quotation enclosing the block. A list item draws
// its own rails beside its marker, so its block carries no prefix of its own.
func (b Block) quotation() *prefixMark {
	if item, ok := b.body.(*listItem); ok {
		return item.prefix.rails
	}
	return b.prefix.rails
}

// Only the first unsettled block may have a prior placement. Layout
// reports how many of its leading rows are unchanged at the same width.
type blockBody interface {
	layout(ctx context.Context, width int, prior placedBody) (body placedBody, kept int, err error)
}

// A placed body always returns fresh row descriptors so the enclosing block
// can translate offsets. Only a public caller needs writable spans.
type placedBody interface {
	height() int
	draw(v grid.View)
	project(ctx context.Context, from int, ownership rowOwnership) ([]text.Row, error)
}

type rowOwnership bool

const (
	borrowedRows rowOwnership = false
	ownedRows    rowOwnership = true
)

func (o rowOwnership) line(line text.Line) text.Line {
	if o == ownedRows {
		return line.Clone()
	}
	return line
}

// textBody is wrapped paragraphs and headings.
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

func (r wrappedRows) project(_ context.Context, from int, ownership rowOwnership) ([]text.Row, error) {
	rows := make([]text.Row, len(r)-from)
	for i, row := range r[from:] {
		rows[i] = text.Row{Content: ownership.line(row.Line), Joined: row.Joined, Gap: row.Gap}
	}
	return rows, nil
}

// embeddedBody is an extension's drawable. It keeps its own geometry so text
// projection cannot flatten its drawing contract.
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

func (p placedEmbedded) project(_ context.Context, from int, _ rowOwnership) ([]text.Row, error) {
	return text.ProjectedRows(p.child, p.width, p.rows)[from:], nil
}

// codeBody is the source lines of code or mathematics that no extension draws,
// shown as written: wrapped, or clipped where wrapping would misplace a formula.
type codeBody struct {
	lines sequence[text.Line]
	wrap  bool
	kept  int // complete lines retained from a previous fence
}

func (b codeBody) layout(_ context.Context, width int, earlier placedBody) (placedBody, int, error) {
	placed := &placedCode{}
	from, kept := 0, 0
	if old, ok := earlier.(*placedCode); ok && b.kept > 0 {
		kept = sort.Search(old.rows.len(), func(i int) bool { return old.rows.at(i).line >= b.kept })
		placed.rows, from = old.rows.prefix(kept), b.kept
	}
	for index, line := range b.lines.from(from) {
		if !b.wrap {
			placed.rows.push(codeRow{Line: line.Truncate(width, ""), line: index})
			continue
		}
		for _, row := range line.Wrap(width) {
			placed.rows.push(codeRow{Wrapped: row, line: index})
		}
	}
	return placed, kept, nil
}

// placedCode is a code body at one width.
type placedCode struct {
	rows sequence[codeRow]
}

// codeRow is a row of code and the zero-based source line it shows.
type codeRow struct {
	text.Wrapped
	line int
}

func (p *placedCode) height() int { return p.rows.len() }

func (p *placedCode) draw(v grid.View) {
	visible := v.Visible()
	for y := max(0, visible.Min.Y); y < min(p.rows.len(), visible.Max.Y); y++ {
		p.rows.at(y).Draw(v, 0, y)
	}
}

func (p *placedCode) project(_ context.Context, from int, ownership rowOwnership) ([]text.Row, error) {
	rows := make([]text.Row, 0, p.rows.len()-from)
	for _, row := range p.rows.from(from) {
		rows = append(rows, text.Row{Content: ownership.line(row.Line), SourceLine: row.line + 1, Joined: row.Joined, Gap: row.Gap})
	}
	return rows, nil
}

// ruleBody is a thematic break: one row of a repeated glyph.
type ruleBody struct{ glyph text.Span }

func (b ruleBody) layout(context.Context, int, placedBody) (placedBody, int, error) { return b, 0, nil }

func (ruleBody) height() int { return 1 }

func (b ruleBody) draw(v grid.View) { text.Line{b.glyph}.Tile(v, 0) }

func (ruleBody) project(_ context.Context, from int, _ rowOwnership) ([]text.Row, error) {
	return []text.Row{{}}[from:], nil
}

// Nested blocks share the immutable quotation rails; list items own their markers.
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

func (p blockLayout) project(ctx context.Context, from int, ownership rowOwnership) ([]text.Row, error) {
	if p.body == nil {
		return nil, nil
	}
	rows, err := p.body.project(ctx, from, ownership)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Offset = layout.Translate(rows[i].Offset, p.left)
	}
	return rows, nil
}

var _ grid.Drawable = Block{}
