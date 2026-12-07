package markdown

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	gparser "github.com/yuin/goldmark/parser"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Render normalizes invalid UTF-8 and NUL before parsing so every syntax uses the
// same characters and offsets. The snapshot can be measured, drawn or prepared
// at a width. An empty source produces an empty snapshot. A parse failure
// and cancellation return nil. Cancellation between blocks stops further peer
// calls. Extension errors accompany a completed snapshot with readable content.
func Render(ctx context.Context, source string, look Look) (*Snapshot, error) {
	frozen := cloneLook(look)
	return render(ctx, source, &frozen, nil)
}

// render only reads look, so a bound renderer shares the copy it froze at
// construction across every snapshot. That copy's address also tells render
// whether earlier came from the same look and so has blocks it may keep.
func render(ctx context.Context, source string, look *Look, earlier *Snapshot) (*Snapshot, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	if source == "" {
		return &Snapshot{}, nil
	}
	normalized := normalizeSource(source)
	kept := earlier.keep(normalized, look)
	r := &renderer{look: look, source: []byte(normalized[kept.tail:]), tail: kept.tail, blocks: kept.blocks, diagnostics: kept.diagnostics}
	references := gparser.NewContext()
	root, err := parse(r.source, references)
	if err != nil {
		return nil, err
	}
	if kept.tail > 0 && len(references.References()) > 0 {
		// A definition can resolve a reference in any block, kept ones included.
		return render(ctx, source, look, nil)
	}
	r.render(ctx, root)
	if cause := context.Cause(ctx); cause != nil {
		if len(r.diagnostics) == 0 {
			return nil, cause
		}
		return nil, joinDiagnostics(r.diagnostics, cause)
	}
	snapshot := &Snapshot{blocks: r.blocks}
	if len(references.References()) == 0 {
		snapshot.settled = r.settle(normalized)
	}
	if kept.tail > 0 {
		if err := snapshot.carry(ctx, kept.layout, kept.blocks.len()); err != nil {
			return nil, joinDiagnostics(r.diagnostics, err)
		}
	}
	return snapshot, joinDiagnostics(r.diagnostics)
}

func joinDiagnostics(diagnostics []*ExtensionError, more ...error) error {
	all := make([]error, 0, len(diagnostics)+len(more))
	for _, diagnostic := range diagnostics {
		all = append(all, diagnostic)
	}
	return errors.Join(append(all, more...)...)
}

// settledPrefix is the part of a render that a render of a longer source keeps.
type settledPrefix struct {
	look *Look
	// source runs through the line that opened the first unsettled block. A
	// longer source that starts with it made the same block decisions up to there.
	source string
	// tail is where that line starts. The settled blocks and their diagnostics all
	// come from source before it.
	tail        int
	blocks      int
	diagnostics []*ExtensionError
}

// kept is what a render takes over from an earlier snapshot.
type kept struct {
	tail        int
	blocks      sequence[Block]
	diagnostics []*ExtensionError
	layout      *documentLayout
}

func (d *Snapshot) keep(normalized string, look *Look) kept {
	if d == nil || d.settled == nil || d.settled.look != look || !strings.HasPrefix(normalized, d.settled.source) {
		return kept{}
	}
	s := d.settled
	// Clipped, so the tail's diagnostics are appended to a copy, not into d's.
	return kept{tail: s.tail, blocks: d.blocks.prefix(s.blocks), diagnostics: slices.Clip(s.diagnostics), layout: d.layout.Load()}
}

// opening records where a top-level block starts and how many blocks precede it.
// An unknown position is negative.
type opening struct{ at, blocks int }

// settle keeps every block before the last top-level block whose opening line has
// ended. Markdown decides block structure a line at a time without looking back,
// so once that line has ended, no later byte can reopen or extend a block before
// it. A reference definition does reach back, and settle is not asked then.
func (r *renderer) settle(normalized string) *settledPrefix {
	if slices.ContainsFunc(r.opened, func(o opening) bool { return o.at < 0 }) {
		return nil
	}
	for i := len(r.opened) - 1; i >= 0; i-- {
		start := r.opened[i].at
		end := strings.IndexByte(normalized[start:], '\n')
		if end < 0 {
			continue
		}
		line := strings.LastIndexByte(normalized[:start], '\n') + 1
		// A table keeps the position of the paragraph it was cut from, so every
		// block opened on this line belongs to the tail.
		for i > 0 && r.opened[i-1].at >= line {
			i--
		}
		blocks := r.opened[i].blocks
		var diagnostics []*ExtensionError
		for _, diagnostic := range r.diagnostics {
			if diagnostic.Block < blocks {
				diagnostics = append(diagnostics, diagnostic)
			}
		}
		return &settledPrefix{look: r.look, source: normalized[:start+end+1], tail: line, blocks: blocks, diagnostics: diagnostics}
	}
	return nil
}

type frame struct {
	indent int
	rails  *prefixMark
	marker *prefixMark
	body   grid.Style
	tight  bool
	blocks *sequence[Block]
	// Nested extension failures identify their containing public result block.
	topBlock *int
	// Nested blocks inherit list tightness so a tight item cannot become loose
	// merely because it contains another list.
	dense bool
}

// place reserves the next columns for a mark, at least as many as it needs,
// and sets the mark against their right edge so that ordered markers of
// different lengths end in one column and their items start in another.
func (f *frame) place(span text.Span, columns int) *prefixMark {
	width := text.Width(span.Text)
	columns = max(columns, width)
	mark := &prefixMark{column: layout.Sum(f.indent, columns-width), span: span}
	f.indent = layout.Sum(f.indent, columns)
	return mark
}

type renderer struct {
	look *Look
	// source is the normalized source from tail on; parser offsets address it.
	source      []byte
	tail        int
	blocks      sequence[Block]
	opened      []opening
	diagnostics []*ExtensionError
}

func (r *renderer) push(b Block, in frame) {
	b.prefix = blockPrefix{indent: in.indent, rails: in.rails}
	b.blankBefore = !in.tight
	in.blocks.push(b)
}

func (r *renderer) blockIndex(in frame) int {
	if in.topBlock != nil {
		return *in.topBlock
	}
	return r.blocks.len()
}

type renderAction struct {
	node  ast.Node
	frame frame
}

// Markdown nesting is untrusted input, so an explicit action stack bounds
// goroutine stack usage independently of document depth. Top-level blocks are
// rendered one at a time so each records where it opened.
func (r *renderer) render(ctx context.Context, root ast.Node) {
	in := frame{body: r.look.Text, blocks: &r.blocks}
	var stack []renderAction
	for child := root.FirstChild(); child != nil && ctx.Err() == nil; child = child.NextSibling() {
		at := child.Pos()
		if at >= 0 {
			at += r.tail
		}
		r.opened = append(r.opened, opening{at: at, blocks: r.blocks.len()})
		stack = append(stack[:0], renderAction{node: child, frame: in})
		for len(stack) > 0 && ctx.Err() == nil {
			last := len(stack) - 1
			action := stack[last]
			stack = stack[:last]
			r.block(ctx, action.node, action.frame, &stack)
		}
	}
}

// Reverse scheduling preserves source order on the action stack. Tightness
// belongs to each child's position among its siblings.
func (r *renderer) scheduleChildren(stack *[]renderAction, n ast.Node, in frame) {
	for child := n.LastChild(); child != nil; child = child.PreviousSibling() {
		at := in
		first := child.PreviousSibling() == nil
		at.tight = (in.tight && first) || (in.dense && !first)
		*stack = append(*stack, renderAction{node: child, frame: at})
	}
}

// Raw HTML is omitted because interpreting tags would add a second markup engine
// and printing them verbatim would expose syntax as document content.
func (r *renderer) block(ctx context.Context, n ast.Node, in frame, stack *[]renderAction) {
	switch node := n.(type) {
	case *ast.Heading:
		r.push(Block{body: textBody(r.inline(node, r.look.heading(node.Level)))}, in)
	case *ast.Paragraph, *ast.TextBlock:
		r.push(Block{body: textBody(r.inline(node, in.body))}, in)
	case *ast.List:
		r.list(node, in, stack)
	case *ast.ListItem:
		r.listItem(node, in, stack)
	case *ast.Blockquote:
		inner := in
		bar := cmp.Or(r.look.Glyphs.Bar, " ")
		rail := text.Span{Text: bar + " ", Style: r.look.Rail}
		inner.rails = inner.place(rail, 0)
		inner.rails.next = in.rails
		inner.body = r.look.Quote
		// A tight list joins only its items' own children; a quotation inside an
		// item spaces its blocks as any quotation does.
		inner.dense = false
		r.scheduleChildren(stack, node, inner)
	case *ast.FencedCodeBlock:
		r.code(ctx, node, r.fenceLanguage(node), in)
	case *ast.CodeBlock:
		r.code(ctx, node, "", in)
	case *mathBlock:
		r.math(ctx, node, in)
	case *ast.ThematicBreak:
		r.push(Block{body: ruleBody{glyph: text.Span{Text: r.look.Glyphs.Divider, Style: r.look.Rule}}}, in)
	case *east.Table:
		r.table(node, in)
	case *ast.HTMLBlock:
	default:
		r.scheduleChildren(stack, n, in)
	}
}

func (r *renderer) list(n *ast.List, in frame, stack *[]renderAction) {
	// Zero is a valid ordered-list start; only unordered lists omit numbering.
	number := max(n.Start, 0)
	index := n.ChildCount() - 1
	// Ordinals only grow, so the last item's marker is the widest.
	columns := text.Width(r.bullet(n, ordinal(number, index)).Text)
	for item := n.LastChild(); item != nil; item = item.PreviousSibling() {
		marker := r.bullet(n, ordinal(number, index))
		inner := in
		inner.marker = inner.place(marker, columns)
		// The first item inherits spacing from the enclosing frame; later items use the
		// list's own tightness. Otherwise a tight list would join the preceding paragraph.
		inner.tight = (index == 0 && in.tight) || (index > 0 && n.IsTight)
		inner.dense = n.IsTight
		*stack = append(*stack, renderAction{node: item, frame: inner})
		index--
	}
}

func (r *renderer) listItem(n *ast.ListItem, in frame, stack *[]renderAction) {
	item := &listItem{
		prefix: blockPrefix{indent: in.indent, rails: in.rails},
		marker: in.marker,
	}
	index := r.blockIndex(in)
	in.blocks.push(Block{body: item, blankBefore: !in.tight})
	in.blocks, in.topBlock, in.marker = &item.body.blocks, &index, nil
	r.scheduleChildren(stack, n, in)
}

func ordinal(start, index int) int {
	if index <= 0 {
		return start
	}
	return layout.Translate(start, index)
}

// unmarkedIndent is a bullet's width when the look draws none; unruledColumnGap
// separates table columns when it draws no bar.
const (
	unmarkedIndent   = "  "
	unruledColumnGap = "  "
)

func (r *renderer) bullet(n *ast.List, number int) text.Span {
	if n.IsOrdered() {
		return text.Span{Text: strconv.Itoa(number) + ". ", Style: r.look.Marker}
	}
	if r.look.Glyphs.Bullet == "" {
		// No bullet to draw, and the indent still has to happen or a list reads as a
		// paragraph with odd line breaks.
		return text.Span{Text: unmarkedIndent, Style: r.look.Marker}
	}
	return text.Span{Text: r.look.Glyphs.Bullet + " ", Style: r.look.Marker}
}

func (r *renderer) fenceLanguage(node *ast.FencedCodeBlock) string {
	if node.Info != nil {
		for word := range bytes.FieldsSeq(node.Info.Segment.Value(r.source)) {
			return markdownText(string(word))
		}
	}
	return ""
}

// mathFenceLanguage marks a fenced code block as display mathematics.
const mathFenceLanguage = "math"

func (r *renderer) code(ctx context.Context, n ast.Node, language string, in frame) {
	if strings.EqualFold(language, mathFenceLanguage) {
		r.math(ctx, n, in)
		return
	}
	source := strings.Join(r.sourceLines(n), "\n")
	var child grid.Drawable
	err := ErrUnhandled
	if render := r.look.RenderCode; render != nil {
		child, err = render(ctx, language, source)
	}
	r.embed(FencedCode, language, source, in, child, err)
}

func (r *renderer) math(ctx context.Context, n ast.Node, in frame) {
	source := strings.Join(r.sourceLines(n), "\n")
	var child grid.Drawable
	err := ErrUnhandled
	if render := r.look.RenderMath; render != nil {
		child, err = render(ctx, source, nil)
	}
	r.embed(DisplayMath, "", source, in, child, err)
}

func (r *renderer) embed(kind Extension, info, source string, in frame, child grid.Drawable, err error) {
	if err == ErrUnhandled { //nolint:errorlint // Only an explicit decline suppresses diagnostics; joined failures remain observable.
		child, err = nil, nil
	} else if grid.IsNilDrawable(child) {
		child = nil
		if err == nil {
			err = content.ErrInvalidResult
		}
	}
	if err != nil {
		r.diagnostics = append(r.diagnostics, &ExtensionError{Block: r.blockIndex(in), Extension: kind, Info: info, Err: err})
	}
	if child == nil {
		var lines []text.Line
		for line := range strings.SplitSeq(source, "\n") {
			lines = append(lines, text.Of(line, r.look.Block))
		}
		child = text.NewBlock(text.BlockConfig{Lines: lines, Wrap: kind != DisplayMath})
	}
	r.push(Block{body: embeddedBody{child: child}}, in)
}

func (r *renderer) sourceLines(n ast.Node) []string {
	lines := n.Lines()
	source := make([]string, 0, lines.Len())
	for i := range lines.Len() {
		segment := lines.At(i)
		source = append(source, strings.TrimRight(string(segment.Value(r.source)), "\n"))
	}
	return source
}

// Character references cannot introduce Markdown structure. Their whitespace must
// survive the single-line projection so terminal control filtering cannot join words.
var inlineWhitespace = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\f", " ")

const (
	maxEntityLength        = len("&CounterClockwiseContourIntegral;")
	maxDecimalEntityDigits = 7
	maxHexEntityDigits     = 6
)

// CommonMark normalization precedes parsing so code, references and extension
// bodies share the same characters and all parser offsets address that source.
// Every revision of a stream normalizes its whole source, so each step first
// checks with a fast scan whether it has anything to change.
func normalizeSource(source string) string {
	const replacement = string(utf8.RuneError)
	if !utf8.ValidString(source) {
		source = strings.ToValidUTF8(source, replacement)
	}
	if strings.IndexByte(source, 0) >= 0 {
		source = strings.ReplaceAll(source, "\x00", replacement)
	}
	return text.NormalizeLineEndings(source)
}

// table retains cells until layout. A table is the one markdown block whose shape
// depends on its contents and on the final region at the same time; flattening it
// during parsing loses the information needed to make a narrow table readable.
func (r *renderer) table(n *east.Table, in frame) {
	rows, header := r.cells(n)
	if len(rows) == 0 {
		return
	}
	r.push(Block{
		body: &table{
			rows: rows, aligns: columnAlignments(n.Alignments), header: header,
			separator: text.Of(r.column(), r.look.Rail).Field(),
			divider:   text.Of(r.look.Glyphs.Divider, r.look.Rule).Field(),
			rail:      r.look.Rail, rule: r.look.Rule,
		},
	}, in)
}

// cells reads the table into styled cells and says whether the first row is its
// heading. Cells remain logical lines; wrapping belongs to table layout.
func (r *renderer) cells(n *east.Table) (rows [][]text.Line, header bool) {
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		style := r.look.Text
		if _, is := child.(*east.TableHeader); is {
			style = r.look.Strong
			header = header || len(rows) == 0
		}
		var row []text.Line
		for cell := child.FirstChild(); cell != nil; cell = cell.NextSibling() {
			// Markdown table syntax cannot express a line break inside a cell, and
			// inline content always yields at least one, possibly empty, line.
			row = append(row, r.inline(cell, style)[0].Field())
		}
		rows = append(rows, row)
	}
	return rows, header
}

// column is what goes between two cells: the look's bar where it has one, and room
// where it does not — because two columns run together is worse than a table with no
// lines in it.
func (r *renderer) column() string {
	if r.look.Glyphs.Bar == "" {
		return unruledColumnGap
	}
	return " " + r.look.Glyphs.Bar + " "
}
