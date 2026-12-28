// Package markdown renders Markdown for the terminal. Functions in the [Look] draw code and
// mathematics, so that this module does not depend on other parsers.
package markdown

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync/atomic"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/persistent"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Snapshot is a rendered document. It keeps its layout for the last width. Nil and the zero
// value are an empty document. It is safe for concurrent use if the embedded drawables are.
// A Snapshot must not be copied after first use.
type Snapshot struct {
	blocks persistent.Sequence[Block]
	// settled is what a render of a longer source can keep. It may be nil.
	settled *settledPrefix
	layout  atomic.Pointer[documentLayout]
}

// Blocks returns the top-level blocks. A list item is one block together with its children.
func (s *Snapshot) Blocks() []Block {
	if s == nil {
		return nil
	}
	blocks := make([]Block, s.blocks.Len())
	for i, block := range s.blocks.From(0) {
		blocks[i] = block
	}
	return blocks
}

type placedBlock struct {
	// block is the index in the snapshot. A block without rows has no place.
	block  int
	top    int
	layout blockLayout
	// gap is the quotation that contains this block and the one before it. Its bars
	// continue through the blank row between them.
	gap *prefixMark
}

type documentLayout struct {
	places persistent.Sequence[placedBlock]
	// rows is filled only when the text is needed, because measuring does not need it.
	rows          atomic.Pointer[persistent.Sequence[text.Row]]
	width, height int
}

// ownedRows copies the spans, so that the caller can change them.
func ownedRows(shared persistent.Sequence[text.Row]) []text.Row {
	rows := make([]text.Row, shared.Len())
	count := 0
	for i, row := range shared.From(0) {
		count += len(row.Content)
		rows[i] = row
	}
	spans := make(text.Line, count)
	for i, row := range rows {
		if len(row.Content) == 0 {
			rows[i].Content = nil
			continue
		}
		n := copy(spans, row.Content)
		rows[i].Content = spans[:n:n]
		spans = spans[n:]
	}
	return rows
}

// HeightForWidth panics if the number of rows overflows an int.
func (s *Snapshot) HeightForWidth(width int) int { return s.arrange(width).height }

// Draw uses the full width of the view even where it is clipped. It panics if the number of
// rows overflows an int.
func (s *Snapshot) Draw(v grid.View) {
	width, _ := v.Size()
	s.arrange(width).Draw(v)
}

// HeightForWidth ignores the width, because the layout has a fixed one.
func (d *documentLayout) HeightForWidth(int) int { return d.height }

func (d *documentLayout) Draw(v grid.View) {
	visible := v.Visible()
	if visible.Empty() {
		return
	}
	first := sort.Search(d.places.Len(), func(index int) bool {
		placed := d.places.At(index)
		return placed.top+placed.layout.height > visible.Min.Y
	})
	for _, placed := range d.places.From(first) {
		if placed.gap != nil && placed.top-1 < visible.Max.Y {
			placed.gap.draw(v.Sub(grid.Area(0, placed.top-1, d.width-1, 1)), 0)
		}
		if placed.top >= visible.Max.Y {
			break
		}
		placed.layout.draw(v.Sub(grid.Area(0, placed.top, d.width, placed.layout.height)))
	}
}

// Rows returns a copy. Its rows share an allocation, so use [text.Row.Clone] to keep a
// single one. It panics if the number of rows overflows an int.
func (s *Snapshot) Rows(width int) []text.Row {
	return s.arrange(width).Rows(width)
}

// RowSequence shares the rows, which must not be changed. It panics if the number of rows
// overflows an int.
func (s *Snapshot) RowSequence(width int) persistent.Sequence[text.Row] {
	return s.arrange(width).RowSequence(width)
}

func (d *documentLayout) Rows(width int) []text.Row { return ownedRows(d.RowSequence(width)) }

func (d *documentLayout) RowSequence(int) persistent.Sequence[text.Row] {
	rows, _ := d.prepareRows(context.Background())
	return rows
}

func (s *Snapshot) arrange(width int) *documentLayout {
	result, _ := s.prepareLayout(context.Background(), width)
	return result
}

var (
	_ grid.WidthPreparer     = (*Snapshot)(nil)
	_ text.SequenceProjector = (*Snapshot)(nil)
)

// PrepareWidth computes the layout and the text for a width in advance. It checks ctx
// between blocks. A width of zero or less gives no rows. A layout for another width can
// replace the result, so read it with [Snapshot.PreparedLayout]. It panics if the number of
// rows overflows an int.
func (s *Snapshot) PrepareWidth(ctx context.Context, width int) error {
	prepared, err := s.prepareLayout(ctx, width)
	if err != nil {
		return err
	}
	_, err = prepared.prepareRows(ctx)
	return err
}

// PreparedLayout returns the layout for a width if [Snapshot.PrepareWidth] has finished it,
// and does no work itself. The layout stays valid when the snapshot is laid out for another
// width. It implements [text.SequenceProjector].
func (s *Snapshot) PreparedLayout(width int) (grid.Drawable, bool) {
	if s == nil {
		return &documentLayout{}, true
	}
	result := s.layout.Load()
	if result == nil || result.width != width || result.rows.Load() == nil {
		return nil, false
	}
	return result, true
}

func (s *Snapshot) prepareLayout(ctx context.Context, width int) (*documentLayout, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	if s == nil {
		return &documentLayout{}, nil
	}
	previous := s.layout.Load()
	if previous != nil && previous.width == width {
		return previous, nil
	}
	placement := arrangement{width: width, places: new(persistent.Builder[placedBlock])}
	if _, err := placement.extend(ctx, s.blocks, 0, nil); err != nil {
		return nil, err
	}
	result := placement.layout()
	// Another goroutine may have stored a layout for this width, which can already have its
	// rows.
	for !s.layout.CompareAndSwap(previous, result) {
		previous = s.layout.Load()
		if previous != nil && previous.width == width {
			return previous, nil
		}
	}
	return result, nil
}

type arrangement struct {
	places        *persistent.Builder[placedBlock]
	width, height int
	quotation     *prefixMark // encloses the last placed block
}

func (a *arrangement) layout() *documentLayout {
	return &documentLayout{places: a.places.Sequence(), width: a.width, height: a.height}
}

// extend places the blocks from index from on. It returns how many leading rows of the
// document are still the same.
func (a *arrangement) extend(ctx context.Context, blocks persistent.Sequence[Block], from int, prior *blockLayout) (int, error) {
	retained := a.height
	for index, block := range blocks.From(from) {
		if err := context.Cause(ctx); err != nil {
			return 0, err
		}
		placed, kept, err := block.prepareLayout(ctx, a.width, prior)
		if err != nil {
			return 0, err
		}
		prior = nil
		a.place(index, placed, block.blankBefore)
		if kept > 0 {
			retained = a.height - placed.height + kept
		}
	}
	return retained, context.Cause(ctx)
}

// carry takes over the first kept blocks from an earlier layout. The next block gets its
// own earlier layout, to find out which of its rows are still the same.
func (s *Snapshot) carry(ctx context.Context, earlier *documentLayout, kept int) error {
	if earlier == nil {
		return nil
	}
	shared := sort.Search(earlier.places.Len(), func(index int) bool { return earlier.places.At(index).block >= kept })
	placement := arrangement{width: earlier.width, places: earlier.places.Keep(shared)}
	if shared > 0 {
		last := earlier.places.At(shared - 1)
		placement.height, placement.quotation = last.top+last.layout.height, last.layout.quotation
	}
	var prior *blockLayout
	if shared < earlier.places.Len() {
		if next := earlier.places.At(shared); next.block == kept {
			prior = &next.layout
		}
	}
	keptRows, err := placement.extend(ctx, s.blocks, kept, prior)
	if err != nil {
		return err
	}
	result := placement.layout()
	if rows := earlier.rows.Load(); rows != nil {
		if _, err := result.publishRows(ctx, shared, rows.Keep(keptRows)); err != nil {
			return err
		}
	}
	s.layout.Store(result)
	return nil
}

func (a *arrangement) place(index int, block blockLayout, blankBefore bool) {
	if block.height == 0 {
		return
	}
	top := a.height
	var gap *prefixMark
	if blankBefore && top > 0 {
		top = layout.Sum(top, 1)
		gap = sharedRails(a.quotation, block.quotation)
	}
	end := layout.Sum(top, block.height)
	if end-top != block.height {
		panic("markdown: document row space exhausted")
	}
	a.places.Append(placedBlock{block: index, top: top, layout: block, gap: gap})
	a.height, a.quotation = end, block.quotation
}

// sharedRails returns the innermost quotation that contains both blocks. It compares
// addresses, so two neighboring quotations are never the same.
func sharedRails(previous, next *prefixMark) *prefixMark {
	for ; previous != nil; previous = previous.next {
		for mark := next; mark != nil; mark = mark.next {
			if mark == previous {
				return previous
			}
		}
	}
	return nil
}

func (d *documentLayout) prepareRows(ctx context.Context) (persistent.Sequence[text.Row], error) {
	if err := context.Cause(ctx); err != nil {
		return persistent.Sequence[text.Row]{}, err
	}
	if ready := d.rows.Load(); ready != nil {
		return *ready, nil
	}
	return d.publishRows(ctx, 0, new(persistent.Builder[text.Row]))
}

// publishRows appends the rows of the places from index from on. rows already holds all
// rows above them and possibly the first ones of that place.
func (d *documentLayout) publishRows(ctx context.Context, from int, rows *persistent.Builder[text.Row]) (persistent.Sequence[text.Row], error) {
	for _, placed := range d.places.From(from) {
		if err := context.Cause(ctx); err != nil {
			return persistent.Sequence[text.Row]{}, err
		}
		for rows.Len() < placed.top {
			rows.Append(text.Row{})
		}
		if err := placed.layout.project(ctx, rows.Len()-placed.top, rows); err != nil {
			return persistent.Sequence[text.Row]{}, err
		}
	}
	if err := context.Cause(ctx); err != nil {
		return persistent.Sequence[text.Row]{}, err
	}
	result := rows.Sequence()
	if !d.rows.CompareAndSwap(nil, &result) {
		// Another goroutine was first. All readers must share its rows.
		return *d.rows.Load(), nil
	}
	return result, nil
}

// Look is the appearance of a document. The zero value uses the terminal's default style.
type Look struct {
	Text grid.Style
	// Headings has a style for each level. Deeper levels use the last one.
	Headings []grid.Style

	Strong   grid.Style
	Emphasis grid.Style
	Struck   grid.Style
	Code     grid.Style
	Block    grid.Style
	// Link is the style of links. Only http, https and mailto become hyperlinks, because a
	// document is untrusted.
	Link grid.Style
	// Target is the style of the address behind a link. The zero style leaves it out,
	// except where the label shows another address.
	Target grid.Style
	Quote  grid.Style
	Rail   grid.Style
	Marker grid.Style
	Rule   grid.Style

	Glyphs Glyphs

	// RenderCode draws a code block. language is that of the fence and empty for indented
	// code. RenderMath draws a formula between $$ lines or in a math fence. Both run during
	// the render and can return a drawable together with an error. Nil and [ErrUnhandled]
	// show the source.
	RenderCode func(ctx context.Context, language, source string) (grid.Drawable, error)
	RenderMath content.Renderer
}

// Extension is the syntax that an [ExtensionError] comes from.
type Extension uint8

const (
	_ Extension = iota
	FencedCode
	DisplayMath
)

func (e Extension) String() string {
	switch e {
	case FencedCode:
		return "fenced code"
	case DisplayMath:
		return "display math"
	default:
		return fmt.Sprintf("extension %d", uint8(e))
	}
}

// ErrUnhandled is returned by a function of the [Look] that does not draw this source. It
// is not reported.
var ErrUnhandled = errors.New("markdown: extension not handled")

// ExtensionError is a failure to draw one block. Block is its index in [Snapshot.Blocks],
// and in a list that of the whole item.
type ExtensionError struct {
	Block     int
	Extension Extension
	Info      string
	Err       error
}

func (e *ExtensionError) Error() string {
	return fmt.Sprintf("markdown: block %d %v (%q): %q", e.Block, e.Extension, e.Info, e.Err)
}

func (e *ExtensionError) Unwrap() error { return e.Err }

// Glyphs are the characters that a document is drawn with. The zero value draws none and
// keeps their space. Use [GlyphsFor] for a locale.
type Glyphs struct {
	Bullet             string
	Bar                string
	Divider            string
	Checked, Unchecked string
}

func Unicode() Glyphs {
	return Glyphs{Bullet: "•", Bar: "│", Divider: "─", Checked: "●", Unchecked: "○"}
}

func ASCII() Glyphs {
	return Glyphs{Bullet: "*", Bar: "|", Divider: "-", Checked: "[x]", Unchecked: "[ ]"}
}

// GlyphsFor returns [Unicode] or [ASCII], as [text.PrefersUnicode] decides. An empty locale
// means Unicode.
func GlyphsFor(locale string) Glyphs {
	if text.PrefersUnicode(locale) {
		return Unicode()
	}
	return ASCII()
}

func (l Look) heading(level int) grid.Style {
	if len(l.Headings) == 0 {
		return l.Text
	}
	return l.Headings[min(max(level, 1), len(l.Headings))-1]
}
