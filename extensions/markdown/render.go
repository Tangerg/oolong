package markdown

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	gparser "github.com/yuin/goldmark/parser"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/persistent"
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
	r := &renderer{
		look: look, input: blockContext{Context: gparser.NewContext()},
		blocks: new(persistent.Builder[Block]), diagnostics: new(persistent.Builder[ExtensionError]),
	}
	layout := r.resume(source, earlier)
	kept := r.blocks.Len()
	root, err := r.input.parse(r.source)
	if err != nil {
		return nil, err
	}
	definitions := r.input.References()
	if r.window.start > 0 && (len(definitions) > 0 || r.prior != nil && !r.prior.fits(r, root.FirstChild())) {
		// A definition can resolve earlier links. Even a duplicate can
		// split an item paragraph and change the list's spacing.
		return render(ctx, source, look, nil)
	}
	r.render(ctx, root)
	diagnostics := r.diagnostics.Sequence()
	if cause := context.Cause(ctx); cause != nil {
		if diagnostics.Len() == 0 {
			return nil, cause
		}
		return nil, joinDiagnostics(diagnostics, cause)
	}
	snapshot := &Snapshot{blocks: r.blocks.Sequence(), settled: r.settle(diagnostics)}
	if s := snapshot.settled; s != nil {
		s.references = r.input.prior
		if len(definitions) > 0 {
			s.references = detachReferences(definitions)
		}
	}
	if err := snapshot.carry(ctx, layout, kept); err != nil {
		return nil, joinDiagnostics(diagnostics, err)
	}
	return snapshot, joinDiagnostics(diagnostics)
}

func joinDiagnostics(diagnostics persistent.Sequence[ExtensionError], more ...error) error {
	all := make([]error, 0, diagnostics.Len()+len(more))
	for _, diagnostic := range diagnostics.From(0) {
		// A caller may edit the exported fields of a returned error.
		all = append(all, &diagnostic)
	}
	return errors.Join(append(all, more...)...)
}

// settledPrefix is the part of a render that a render of a longer source keeps.
type settledPrefix struct {
	look *Look
	// source is the original prefix through the opening line, or the last
	// complete line inside an open fence. Replay just the normalized opening
	// line before parsing newly arrived input.
	source      string
	opening     string
	blocks      int
	diagnostics persistent.Sequence[ExtensionError]
	references  referenceSet
	partial     continuation
}

// At most one top-level block straddles the cut. Its settled part can
// survive only if the first block of the replay keeps the same shape.
type continuation interface {
	fits(r *renderer, first ast.Node) bool
}

type openFence struct {
	lines persistent.Sequence[text.Line]
	kept  int
}

func (openFence) fits(_ *renderer, first ast.Node) bool {
	_, ok := first.(*ast.FencedCodeBlock)
	return ok
}

type openQuote struct{ rails *prefixMark }

func (openQuote) fits(_ *renderer, first ast.Node) bool {
	_, ok := first.(*ast.Blockquote)
	return ok
}

// openList is the settled items of a list, one block each.
type openList struct {
	shape listShape
	items int
	// loose records whether the settled items, or the blank lines before the
	// first unsettled one, already make the whole list loose.
	loose bool
}

// listShape is what a list's items are drawn for besides their own content: the
// number the first one shows, whether the list is tight, and the columns every
// marker takes. An item added later can change it.
type listShape struct {
	start, columns int
	tight          bool
}

// resume borrows only the immutable prefix of a compatible snapshot.
// Parser offsets are local to this revision's input, including an opening
// line that is replayed to reconstruct the block still being edited.
func (r *renderer) resume(source string, earlier *Snapshot) *documentLayout {
	r.window.raw = source
	if earlier == nil || earlier.settled == nil || earlier.settled.look != r.look || !strings.HasPrefix(source, earlier.settled.source) {
		r.source = []byte(normalizeSource(source))
		return nil
	}
	s := earlier.settled
	r.blocks = earlier.blocks.Keep(s.blocks)
	r.diagnostics = s.diagnostics.Keep(s.diagnostics.Len())
	r.input.prior = s.references
	r.prior = s.partial
	r.source = r.window.after(s)
	return earlier.layout.Load()
}

func (r *renderer) continued(n ast.Node) continuation {
	if n.PreviousSibling() == nil && n.Parent().Kind() == ast.KindDocument {
		return r.prior
	}
	return nil
}

// A cut lives for one render. Only settle converts parser offsets to raw
// source and the selected node to a count of immutable output blocks.
type cut struct {
	node        ast.Node
	replay      []byte
	end, blocks int
	partial     continuation
}

// Markdown decides block structure one line at a time. The last complete
// opening settles everything before it. Nodes split out of one paragraph
// share its original opening and must all be replayed together.
func (r *renderer) lastEnded(parent ast.Node) cut {
	var last cut
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		at := r.input.opening(n)
		if at < 0 {
			return cut{}
		}
		if at < last.end {
			continue
		}
		newline := bytes.IndexByte(r.source[at:], '\n')
		if newline < 0 {
			break
		}
		line := bytes.LastIndexByte(r.source[:at], '\n') + 1
		end := at + newline + 1
		last = cut{node: n, replay: r.source[line:end], end: end}
	}
	return last
}

// Advance into a container only when there are children to retain. The
// first child of a continued container may itself be the replayed one.
func (r *renderer) keepChildren(n ast.Node) bool {
	if n != r.next.node || n.Parent().Kind() != ast.KindDocument {
		return false
	}
	child := r.lastEnded(n)
	if child.node == nil {
		return r.continued(n) != nil
	}
	if child.node.PreviousSibling() == nil && r.continued(n) == nil {
		return false
	}
	r.next = child
	return true
}

// spaced reports whether a blank line separates two blocks of an item. That
// makes its whole list loose, as a blank line between two items does.
func spaced(item ast.Node) bool {
	for child := item.FirstChild(); child != nil; child = child.NextSibling() {
		if child != item.FirstChild() && child.HasBlankPreviousLines() {
			return true
		}
	}
	return false
}

// Complete lines inside a plain fence never change. A closing delimiter
// can still become ordinary content until its own newline arrives.
func (r *renderer) keepFence(n *ast.FencedCodeBlock, body codeBody) {
	lines := n.Lines()
	count := lines.Len()
	if count > 0 && r.source[lines.At(count-1).Stop-1] != '\n' {
		count--
	}
	if count > 0 {
		r.next.end = lines.At(count - 1).Stop
	}
	if closing := bytes.IndexByte(r.source[r.next.end:], '\n'); closing >= 0 {
		r.next.end += closing + 1
		r.next.blocks++
		r.next.replay = nil
		return
	}
	r.next.partial = openFence{lines: body.lines, kept: body.kept + count}
}

func (r *renderer) settle(diagnostics persistent.Sequence[ExtensionError]) *settledPrefix {
	c := r.next
	if c.node == nil {
		return nil
	}
	n := diagnostics.Len()
	for n > 0 && diagnostics.At(n-1).Block >= c.blocks {
		n--
	}
	return &settledPrefix{
		look: r.look, source: r.window.through(r.source[:c.end]), opening: string(c.replay),
		blocks: c.blocks, diagnostics: diagnostics.Keep(n).Sequence(), partial: c.partial,
	}
}

type frame struct {
	indent int
	rails  *prefixMark
	marker *prefixMark
	body   grid.Style
	tight  bool
	blocks *persistent.Builder[Block]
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
	look        *Look
	input       blockContext
	window      sourceWindow
	source      []byte
	prior       continuation
	next        cut
	blocks      *persistent.Builder[Block]
	diagnostics *persistent.Builder[ExtensionError]
}

func (r *renderer) push(b Block, in frame) {
	b.prefix = blockPrefix{indent: in.indent, rails: in.rails}
	b.blankBefore = !in.tight
	in.blocks.Append(b)
}

type renderAction struct {
	node  ast.Node
	frame frame
	// children replaces a node: they are complete, so frame gets their list item.
	children *persistent.Builder[Block]
}

// Markdown nesting is untrusted input, so an explicit action stack bounds
// goroutine stack usage independently of document depth. Top-level blocks are
// rendered in source order so only one candidate cut needs to survive.
func (r *renderer) render(ctx context.Context, root ast.Node) {
	in := frame{body: r.look.Text, blocks: r.blocks}
	var stack []renderAction
	top := r.lastEnded(root)
	for child := root.FirstChild(); child != nil && ctx.Err() == nil; child = child.NextSibling() {
		if child == top.node {
			r.next = top
		}
		stack = append(stack[:0], renderAction{node: child, frame: in})
		for len(stack) > 0 && ctx.Err() == nil {
			last := len(stack) - 1
			action := stack[last]
			stack = stack[:last]
			if action.children != nil {
				closeItem(action.children, action.frame)
				continue
			}
			if action.node == r.next.node {
				r.next.blocks = r.blocks.Len()
			}
			if action.node.Kind() == ast.KindLinkReferenceDefinition {
				// A definition in the unsettled block can still gain a title.
				r.next = cut{}
			}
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
		r.quotation(node, in, stack)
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
	case *ast.HTMLBlock, *ast.LinkReferenceDefinition:
	default:
		r.scheduleChildren(stack, n, in)
	}
}

func (r *renderer) quotation(n *ast.Blockquote, in frame, stack *[]renderAction) {
	inner := in
	bar := cmp.Or(r.look.Glyphs.Bar, " ")
	rail := text.Span{Text: bar + " ", Style: r.look.Rail}
	inner.rails = inner.place(rail, 0)
	inner.rails.next = in.rails
	if q, ok := r.continued(n).(openQuote); ok {
		inner.rails = q.rails
	}
	if r.keepChildren(n) {
		r.next.partial = openQuote{rails: inner.rails}
	}
	inner.body = r.look.Quote
	// A tight list joins only its items' own children; a quotation inside an
	// item spaces its blocks as any quotation does.
	inner.dense = false
	r.scheduleChildren(stack, n, inner)
}

func (r *renderer) list(n *ast.List, in frame, stack *[]renderAction) {
	prior, _ := r.continued(n).(openList)
	shape := r.shape(n, prior)
	before := prior.items
	if r.keepChildren(n) {
		prior.shape = shape
		for item := r.next.node.PreviousSibling(); item != nil; item = item.PreviousSibling() {
			prior.loose = prior.loose || spaced(item) || item.NextSibling().HasBlankPreviousLines()
			prior.items++
		}
		r.next.partial = prior
	}
	index := before + n.ChildCount() - 1
	for item := n.LastChild(); item != nil; item = item.PreviousSibling() {
		marker := r.bullet(n, ordinal(shape.start, index))
		inner := in
		inner.marker = inner.place(marker, shape.columns)
		// The first item inherits spacing from the enclosing frame; later items use the
		// list's own tightness. Otherwise a tight list would join the preceding paragraph.
		inner.tight = (index == 0 && in.tight) || (index > 0 && shape.tight)
		inner.dense = shape.tight
		*stack = append(*stack, renderAction{node: item, frame: inner})
		index--
	}
}

func (r *renderer) shape(n *ast.List, prior openList) listShape {
	// Zero is a valid ordered-list start; only unordered lists omit numbering.
	start := max(n.Start, 0)
	if prior.items > 0 {
		start = prior.shape.start
	}
	// Ordinals only grow, so the last item's marker is the widest.
	last := ordinal(start, prior.items+n.ChildCount()-1)
	return listShape{start: start, tight: n.IsTight && !prior.loose, columns: text.Width(r.bullet(n, last).Text)}
}

func (l openList) fits(r *renderer, first ast.Node) bool {
	list, ok := first.(*ast.List)
	return ok && r.shape(list, l) == l.shape
}

func (r *renderer) listItem(n *ast.ListItem, in frame, stack *[]renderAction) {
	children := new(persistent.Builder[Block])
	*stack = append(*stack, renderAction{children: children, frame: in})
	in.blocks = children
	r.scheduleChildren(stack, n, in)
}

func closeItem(children *persistent.Builder[Block], in frame) {
	in.blocks.Append(Block{blankBefore: !in.tight, body: &listItem{
		body:   &Snapshot{blocks: children.Sequence()},
		prefix: blockPrefix{indent: in.indent, rails: in.rails},
		marker: in.marker,
	}})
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
	lines := r.sourceLines(n)
	if r.look.RenderCode == nil {
		r.written(n, lines, true, in)
		return
	}
	child, err := r.look.RenderCode(ctx, language, strings.Join(lines, "\n"))
	r.embed(FencedCode, language, lines, in, child, err)
}

func (r *renderer) math(ctx context.Context, n ast.Node, in frame) {
	lines := r.sourceLines(n)
	if r.look.RenderMath == nil {
		r.written(n, lines, false, in)
		return
	}
	child, err := r.look.RenderMath(ctx, strings.Join(lines, "\n"), nil)
	r.embed(DisplayMath, "", lines, in, child, err)
}

// written shows a block's source lines as written. A top-level fence shown this
// way grows: while the source leaves it open, a later render keeps its lines
// that have ended and continues them.
func (r *renderer) written(n ast.Node, lines []string, wrap bool, in frame) {
	prior, _ := r.continued(n).(openFence)
	body := codeBody{lines: r.styled(prior.lines.Keep(prior.kept), lines), wrap: wrap, kept: prior.kept}
	if fence, ok := n.(*ast.FencedCodeBlock); ok && n == r.next.node && n.Parent().Kind() == ast.KindDocument {
		r.keepFence(fence, body)
	}
	r.push(Block{body: body}, in)
}

// styled appends source lines to the ones already shown. A block without any
// still shows one empty line.
func (r *renderer) styled(shown *persistent.Builder[text.Line], lines []string) persistent.Sequence[text.Line] {
	if len(lines) == 0 && shown.Len() == 0 {
		lines = []string{""}
	}
	for _, line := range lines {
		shown.Append(text.Of(line, r.look.Block))
	}
	return shown.Sequence()
}

func (r *renderer) embed(kind Extension, info string, lines []string, in frame, child grid.Drawable, err error) {
	if err == ErrUnhandled { //nolint:errorlint // Only an explicit decline suppresses diagnostics; joined failures remain observable.
		child, err = nil, nil
	} else if grid.IsNilDrawable(child) {
		child = nil
		if err == nil {
			err = content.ErrInvalidResult
		}
	}
	if err != nil {
		// A failure inside a list item belongs to that item, which is the next
		// top-level block until it closes.
		r.diagnostics.Append(ExtensionError{Block: r.blocks.Len(), Extension: kind, Info: info, Err: err})
	}
	if child == nil {
		r.push(Block{body: codeBody{lines: r.styled(new(persistent.Builder[text.Line]), lines), wrap: kind != DisplayMath}}, in)
		return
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

// table retains cells until layout. A table is the one markdown block whose shape
// depends on its contents and on the final region at the same time; flattening it
// during parsing loses the information needed to make a narrow table readable.
func (r *renderer) table(n *east.Table, in frame) {
	// GFM always supplies a header followed by rectangular records.
	// Its delimiter fixes the column count, even for missing or extra cells.
	t := &table{
		rows: make([][]text.Line, 0, n.ChildCount()), aligns: columnAlignments(n.Alignments),
		separator: text.Of(r.column(), r.look.Rail).Field(),
		divider:   text.Of(r.look.Glyphs.Divider, r.look.Rule).Field(),
		rail:      r.look.Rail, rule: r.look.Rule,
	}
	style := r.look.Strong
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		row := make([]text.Line, 0, len(t.aligns))
		for cell := child.FirstChild(); cell != nil; cell = cell.NextSibling() {
			row = append(row, r.inline(cell, style)[0].Field())
		}
		t.rows = append(t.rows, row)
		style = r.look.Text
	}
	r.push(Block{body: t}, in)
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
