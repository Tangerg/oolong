// Package markdown keeps document syntax independent of code and mathematics
// renderers. Immutable source snapshots give provisional and final documents the
// same semantics without importing peer parser dependencies.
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
	"github.com/Tangerg/oolong/ui/core/text"
)

// Snapshot owns the immutable blocks produced by one render and caches layout
// at one width. It retains the original source through the last complete
// line needed to reuse settled blocks. Its zero value and a nil pointer
// both project an empty document.
// Concurrent projections keep their own layout even when another width replaces
// the memo. Embedded drawables must support concurrent reads when used this way.
// A Snapshot must not be copied after first use.
type Snapshot struct {
	blocks sequence[Block]
	// settled is what a render of a longer source may keep, or nil for nothing.
	settled *settledPrefix
	layout  atomic.Pointer[documentLayout]
}

// Blocks returns the top-level blocks in source order. Editing the returned
// slice cannot change this snapshot. A list item retains its marker and children.
func (d *Snapshot) Blocks() []Block {
	if d == nil {
		return nil
	}
	return d.blocks.slice()
}

type placedBlock struct {
	// block indexes the snapshot's blocks; a block with no rows has no place.
	block  int
	top    int
	layout blockLayout
	// gap is the quotation that encloses both this block and the one before it,
	// drawn on the blank row between them so one quotation reads as one. Like a
	// block's own rails, it leaves the last column to content.
	gap *prefixMark
}

type documentLayout struct {
	places sequence[placedBlock]
	// Measuring an embedded drawable must not allocate its complete text extent.
	// Explicit preparation warms this separate memo before a UI owner needs rows.
	rows          atomic.Pointer[rowProjection]
	width, height int
}

type rowProjection struct{ values sequence[text.Row] }

// Only exported rows need writable spans. The renderer owns the text and
// link strings, and ProjectedRows detaches an embedded drawable's input.
func (p *rowProjection) clone(from int) []text.Row {
	rows := make([]text.Row, 0, p.values.len()-from)
	count := 0
	for _, row := range p.values.from(from) {
		count += len(row.Content)
		rows = append(rows, *row)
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

// HeightForWidth prepares missing geometry without materializing text rows.
// It panics if the combined row height does not fit an int.
func (d *Snapshot) HeightForWidth(width int) int { return d.arrange(width).height }

// Draw uses the view's logical width; clipping does not change the layout width.
// It panics if the combined row height does not fit an int.
func (d *Snapshot) Draw(v grid.View) {
	width, _ := v.Size()
	d.arrange(width).Draw(v)
}

// A prepared layout pins its complete Markdown subtree when the document caches
// another width. A smaller view clips those placements instead of reflowing.
func (d *documentLayout) HeightForWidth(int) int { return d.height }

func (d *documentLayout) Draw(v grid.View) {
	visible := v.Visible()
	if visible.Empty() {
		return
	}
	first := sort.Search(d.places.len(), func(index int) bool {
		placed := d.places.at(index)
		return placed.top+placed.layout.height > visible.Min.Y
	})
	for _, placed := range d.places.from(first) {
		if placed.gap != nil && placed.top-1 < visible.Max.Y {
			placed.gap.draw(v.Sub(grid.Area(0, placed.top-1, d.width-1, 1)), 0)
		}
		if placed.top >= visible.Max.Y {
			break
		}
		placed.layout.draw(v.Sub(grid.Area(0, placed.top, d.width, placed.layout.height)))
	}
}

// Rows returns an owned slice. Memoized text remains immutable after caller edits.
// The rows share a span allocation. Use [text.Row.Clone] to retain a single
// row without keeping the rest of the result alive.
// It panics if the combined row height does not fit an int.
func (d *Snapshot) Rows(width int) []text.Row {
	return d.arrange(width).Rows(width)
}

// Rows keeps the same width as the prepared cells, even when the destination clips them.
func (d *documentLayout) Rows(width int) []text.Row {
	_, rows := d.RowsSince(width, nil)
	return rows
}

func (d *documentLayout) RowsSince(_ int, earlier text.Projector) (int, []text.Row) {
	rows, _ := d.prepareRows(context.Background())
	shared := rows.sharedPrefix(earlier)
	return shared, rows.clone(shared)
}

// Full chunks can only be shared by carrying unchanged rows forward.
// Check their identity even when the caller skipped intermediate snapshots.
func (p *rowProjection) sharedPrefix(earlier text.Projector) int {
	previous, ok := earlier.(*documentLayout)
	if !ok || previous == nil {
		return 0
	}
	old := previous.rows.Load()
	if old == nil {
		return 0
	}
	a, b := p.values.full, old.values.full
	shared := 0
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			break
		}
		shared += sequenceChunk
	}
	// The boundary chunk copies row descriptors while keeping their
	// immutable spans. Check only that chunk, including skipped revisions.
	end := min(p.values.len(), old.values.len(), shared+sequenceChunk)
	for shared < end && sharedRow(p.values.at(shared), old.values.at(shared)) {
		shared++
	}
	return shared
}

func sharedRow(a, b *text.Row) bool {
	if a.Offset != b.Offset || a.SourceLine != b.SourceLine || a.Joined != b.Joined || a.Gap != b.Gap {
		return false
	}
	return len(a.Content) == len(b.Content) && (len(a.Content) == 0 || &a.Content[0] == &b.Content[0])
}

func (d *Snapshot) arrange(width int) *documentLayout {
	result, _ := d.prepareLayout(context.Background(), width)
	return result
}

var _ grid.WidthPreparer = (*Snapshot)(nil)

// PrepareWidth completes both wrapping and text projection before a UI owner
// accepts this result. Cancellation is checked between blocks and projections;
// an embedded callback must return before its cancellation can be observed.
// A nonpositive width prepares empty content. Concurrent preparation of another
// width may replace this memo, so readiness must still be read with PreparedLayout.
// It panics if the combined row height does not fit an int.
func (d *Snapshot) PrepareWidth(ctx context.Context, width int) error {
	layout, err := d.prepareLayout(ctx, width)
	if err != nil {
		return err
	}
	_, err = layout.prepareRows(ctx)
	return err
}

// PreparedLayout never starts work. False means that geometry or text rows for
// this width are not ready. A ready layout implements [text.IncrementalProjector]
// and retains its immutable layout tree even after another width replaces the
// snapshot's memo. Embedded content follows Block's passive-content contract.
func (d *Snapshot) PreparedLayout(width int) (grid.Drawable, bool) {
	if d == nil {
		return &documentLayout{}, true
	}
	result := d.layout.Load()
	if result == nil || result.width != width || result.rows.Load() == nil {
		return nil, false
	}
	return result, true
}

func (d *Snapshot) prepareLayout(ctx context.Context, width int) (*documentLayout, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	if d == nil {
		return &documentLayout{}, nil
	}
	previous := d.layout.Load()
	if previous != nil && previous.width == width {
		return previous, nil
	}
	result := &documentLayout{width: width, places: sequenceFor[placedBlock](d.blocks.len())}
	if _, err := result.extend(ctx, &d.blocks, 0, nil); err != nil {
		return nil, err
	}
	// A competing measurement may already have published this width and its rows.
	for !d.layout.CompareAndSwap(previous, result) {
		previous = d.layout.Load()
		if previous != nil && previous.width == width {
			return previous, nil
		}
	}
	return result, nil
}

// extend places blocks from index from on below the blocks already placed.
func (d *documentLayout) extend(ctx context.Context, blocks *sequence[Block], from int, prior *blockLayout) (int, error) {
	retained := d.height
	for index, block := range blocks.from(from) {
		if err := context.Cause(ctx); err != nil {
			return 0, err
		}
		placed, kept, err := block.prepareLayout(ctx, d.width, prior)
		if err != nil {
			return 0, err
		}
		prior = nil
		d.place(index, placed, block.blankBefore)
		if kept > 0 {
			retained = d.height - placed.height + kept
		}
	}
	return retained, context.Cause(ctx)
}

// Carry the immutable block prefix, lending just the next placement
// to the body that can prove which of its rows still have the same layout.
func (d *Snapshot) carry(ctx context.Context, earlier *documentLayout, kept int) error {
	if earlier == nil {
		return nil
	}
	shared := sort.Search(earlier.places.len(), func(index int) bool { return earlier.places.at(index).block >= kept })
	result := &documentLayout{width: earlier.width, places: earlier.places.prefix(shared)}
	if shared > 0 {
		last := result.places.at(shared - 1)
		result.height = last.top + last.layout.height
	}
	var prior *blockLayout
	if shared < earlier.places.len() && earlier.places.at(shared).block == kept {
		prior = &earlier.places.at(shared).layout
	}
	keptRows, err := result.extend(ctx, &d.blocks, kept, prior)
	if err != nil {
		return err
	}
	if rows := earlier.rows.Load(); rows != nil {
		projection := &rowProjection{values: rows.values.prefix(keptRows)}
		if err := result.project(ctx, shared, &projection.values); err != nil {
			return err
		}
		result.rows.Store(projection)
	}
	d.layout.Store(result)
	return nil
}

func (d *documentLayout) place(index int, block blockLayout, blankBefore bool) {
	if block.height == 0 {
		return
	}
	top := d.height
	var gap *prefixMark
	if blankBefore && top > 0 {
		top = layout.Sum(top, 1)
		gap = sharedRails(d.places.at(d.places.len()-1).layout.quotation, block.quotation)
	}
	end := layout.Sum(top, block.height)
	if end-top != block.height {
		panic("markdown: document row space exhausted")
	}
	d.places.push(placedBlock{block: index, top: top, layout: block, gap: gap})
	d.height = end
}

// sharedRails finds the innermost quotation enclosing both neighbours. Each
// quotation owns its rail mark, so two adjacent quotations never pass for one.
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

func (d *documentLayout) prepareRows(ctx context.Context) (*rowProjection, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	if previous := d.rows.Load(); previous != nil {
		return previous, nil
	}
	result := &rowProjection{values: sequenceFor[text.Row](d.height)}
	if err := d.project(ctx, 0, &result.values); err != nil {
		return nil, err
	}
	if d.rows.CompareAndSwap(nil, result) {
		return result, nil
	}
	return d.rows.Load(), nil
}

// project appends the rows of the places from index from on to rows, which
// already holds every row above them and can hold the first of that place's
// own, and a blank row wherever no block is. Each place projects exactly its
// height in rows.
func (d *documentLayout) project(ctx context.Context, from int, rows *sequence[text.Row]) error {
	for _, placed := range d.places.from(from) {
		if err := context.Cause(ctx); err != nil {
			return err
		}
		for rows.len() < placed.top {
			rows.push(text.Row{})
		}
		projected, err := placed.layout.project(ctx, rows.len()-placed.top, borrowedRows)
		if err != nil {
			return err
		}
		rows.push(projected...)
	}
	for rows.len() < d.height {
		rows.push(text.Row{})
	}
	return context.Cause(ctx)
}

// Look uses terminal-default appearance at its zero value so this parser module need not
// depend on the component package that owns application palettes.
type Look struct {
	Text grid.Style
	// One sequence owns heading appearance; deeper levels reuse its final style.
	// A single entry already expresses one style for every heading.
	Headings []grid.Style

	Strong   grid.Style
	Emphasis grid.Style
	Struck   grid.Style
	Code     grid.Style
	Block    grid.Style
	// Styled words retain their address so wrapping cannot change the hyperlink.
	// A document is untrusted, so only http, https and mailto destinations become
	// hyperlinks; any other keeps this style without one.
	Link grid.Style
	// An explicit address helps outputs without hyperlinks. A zero style omits that
	// redundant text when the words already carry a usable link. Address-like labels
	// must match the canonical web host or mail recipients. Differing or ambiguous
	// address labels carry no link; their destination remains visible.
	Target grid.Style
	Quote  grid.Style
	Rail   grid.Style
	Marker grid.Style
	Rule   grid.Style

	// Terminal repertoire varies independently of colour, so the application passes
	// glyphs separately from its palette.
	Glyphs Glyphs

	// RenderCode receives the fence language (empty for indented code) and source.
	// RenderMath receives the source of a display formula or math fence. Both
	// run during preparation and can return readable content with a diagnostic.
	// A nil callback or ErrUnhandled keeps the source visible.
	RenderCode func(ctx context.Context, language, source string) (grid.Drawable, error)
	RenderMath content.Renderer
}

// Extension identifies the syntax that produced an ExtensionError.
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

// ErrUnhandled distinguishes a deliberate decline from backend failure so source
// fallback does not conceal diagnostics.
var ErrUnhandled = errors.New("markdown: extension not handled")

// ExtensionError keeps a zero-based Block index in one Render result so a backend
// failure stays associated with the readable content returned alongside it. A nested
// failure identifies the containing list-item Block, which owns those children.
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

// Glyphs keeps structural spacing at its zero value without assuming the terminal can
// draw decorative characters. [GlyphsFor] makes that capability decision from the
// terminal's locale, as the other format extensions do.
type Glyphs struct {
	Bullet             string
	Bar                string
	Divider            string
	Checked, Unchecked string
}

func Unicode() Glyphs {
	return Glyphs{Bullet: "•", Bar: "│", Divider: "─", Checked: "●", Unchecked: "○"}
}

// ASCII spells task boxes the way Markdown source does, which every reader of the
// format already knows.
func ASCII() Glyphs {
	return Glyphs{Bullet: "*", Bar: "|", Divider: "-", Checked: "[x]", Unchecked: "[ ]"}
}

// GlyphsFor uses the transport-resolved locale because the transport owns the terminal
// environment. An unspecified locale keeps Unicode; an explicit non-UTF encoding
// selects ASCII.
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
