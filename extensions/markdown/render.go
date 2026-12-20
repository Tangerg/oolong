package markdown

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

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
	r := &renderer{look: look, input: blockContext{Context: gparser.NewContext()}}
	layout := r.resume(source, earlier)
	kept := r.blocks.len()
	root, err := r.input.parse(r.source)
	if err != nil {
		return nil, err
	}
	definitions := r.input.References()
	if r.window.start > 0 && (len(definitions) > 0 || !r.fits(root)) {
		// A definition can resolve earlier links. Even a duplicate can
		// split an item paragraph and change the list's spacing.
		return render(ctx, source, look, nil)
	}
	r.render(ctx, root)
	if cause := context.Cause(ctx); cause != nil {
		if len(r.diagnostics) == 0 {
			return nil, cause
		}
		return nil, joinDiagnostics(r.diagnostics, cause)
	}
	snapshot := &Snapshot{blocks: r.blocks, settled: r.settle()}
	if s := snapshot.settled; s != nil {
		s.references = r.input.prior
		if len(definitions) > 0 {
			s.references = detachReferences(definitions)
		}
	}
	if err := snapshot.carry(ctx, layout, kept); err != nil {
		return nil, joinDiagnostics(r.diagnostics, err)
	}
	return snapshot, joinDiagnostics(r.diagnostics)
}

func joinDiagnostics(diagnostics []ExtensionError, more ...error) error {
	all := make([]error, 0, len(diagnostics)+len(more))
	for _, diagnostic := range diagnostics {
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
	diagnostics []ExtensionError
	references  referenceSet
	// fence is set when the first unsettled block is an open fence, and
	// container when it is a child of a top-level list or quotation whose earlier
	// children are settled.
	fence     *openFence
	container *openContainer
}

// openFence is a top-level fenced code block shown as written that the source
// has not closed. Every line of it that has ended stays its line whatever
// follows, so later renders can skip those lines.
type openFence struct {
	lines int
	body  codeBody
}

// openContainer is the settled children of a top-level list or quotation, and
// what a later render needs to continue it after them: the list's shape, or the
// quotation's rail mark, which tells its blocks apart from another quotation's.
type openContainer struct {
	list  *openList
	rails *prefixMark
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
	layout := earlier.layout.Load()
	r.blocks = earlier.blocks.prefix(s.blocks)
	r.diagnostics = s.diagnostics
	r.input.prior = s.references
	r.continued = s.container
	if f := s.fence; f != nil {
		r.fence = &codeBody{lines: f.body.lines.prefix(f.lines), wrap: f.body.wrap, grew: layout.code(s.blocks), kept: f.lines}
	}
	r.source = r.window.after(s)
	return layout
}

// opening records where a top-level block, or a child of a top-level container,
// starts and how many top-level blocks precede it. An unknown position is
// negative.
type opening struct {
	at, blocks int
	// fence is set when the block is a fence shown as written, and container
	// when it is a list or a quotation.
	fence     *writtenFence
	container *writtenContainer
}

// writtenContainer is a top-level list or quotation and where each of its
// children opened: the items of a list, or the blocks a quotation encloses.
type writtenContainer struct {
	node     ast.Node
	children []opening
	// shape is how a list's items were drawn, and rails the mark a quotation's
	// blocks were drawn with.
	shape listShape
	rails *prefixMark
}

type writtenFence struct {
	node *ast.FencedCodeBlock
	body codeBody
}

// settle keeps every block before the last top-level block whose opening line has
// ended. Markdown decides block structure a line at a time without looking back,
// so once that line has ended, no later byte can reopen or extend a block before
// it. The children of a top-level list or quotation settle likewise.
func (r *renderer) settle() *settledPrefix {
	i, line, end := lastEnded(r.source, r.opened)
	switch {
	case i < r.lastDefinition:
		// A definition can gain a title while its paragraph is open.
		// Never carry definitions from an unsettled paragraph or container.
		return nil
	case r.opened[i].fence != nil:
		return r.settleFence(r.opened[i], line, end)
	case r.opened[i].container != nil:
		return r.settleChildren(r.opened[i], line, end)
	}
	return r.settled(end, r.opened[i].blocks, r.source[line:end])
}

// lastEnded finds the last of openings whose opening line has ended, the line
// it starts and the end of that line, or none when a position is unknown.
func lastEnded(source []byte, openings []opening) (i, line, end int) {
	if slices.ContainsFunc(openings, func(o opening) bool { return o.at < 0 }) {
		return -1, 0, 0
	}
	for i = len(openings) - 1; i >= 0; i-- {
		start := openings[i].at
		newline := bytes.IndexByte(source[start:], '\n')
		if newline < 0 {
			continue
		}
		line = bytes.LastIndexByte(source[:start], '\n') + 1
		// Every block cut from one paragraph belongs to the same tail.
		for i > 0 && openings[i-1].at >= line {
			i--
		}
		return i, line, start + newline + 1
	}
	return -1, 0, 0
}

// settleChildren settles the children of a top-level list or quotation as settle
// does top-level blocks: every one before the last whose opening line has ended.
// A later render parses the source from that line and continues the container.
func (r *renderer) settleChildren(opened opening, line, end int) *settledPrefix {
	c := opened.container
	continued := r.continued != nil && r.continues(c.node)
	i, childLine, childEnd := lastEnded(r.source, c.children)
	if i < 0 {
		// Without the positions of its children, the container's own line stands
		// for its first child's, the one a continued container goes on from.
		i, childLine, childEnd = 0, line, end
	}
	if i == 0 && !continued {
		// With no child settled there is nothing to continue. Settled as any
		// block, a list holds no later render to its shape, which would draw the
		// earlier blocks again when it changes.
		return r.settled(end, opened.blocks, r.source[line:end])
	}
	blocks := opened.blocks
	if i > 0 {
		blocks = c.children[i].blocks
	}
	settled := r.settled(childEnd, blocks, r.source[childLine:childEnd])
	settled.container = &openContainer{rails: c.rails}
	if list, ok := c.node.(*ast.List); ok {
		settled.container.list = r.settledItems(list, i, c.shape, continued)
	}
	return settled
}

// settledItems is what a later render needs to continue list after its first
// count items. Only their list's shape still depends on items to come, and a
// render whose list has another shape draws them again.
func (r *renderer) settledItems(list *ast.List, count int, shape listShape, continued bool) *openList {
	items, loose := count, false
	if continued {
		items, loose = r.continued.list.items+count, r.continued.list.loose
	}
	item := list.FirstChild()
	for range count {
		loose = loose || spaced(item) || item.NextSibling().HasBlankPreviousLines()
		item = item.NextSibling()
	}
	return &openList{shape: shape, items: items, loose: loose}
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

// settleFence settles a fence too once its closing line has ended, since nothing
// after that line can reach back into it. Until then, each of its lines that has
// ended is settled as its own. A fence's lines follow its opening line one after
// another, and content starts after that line.
func (r *renderer) settleFence(opened opening, line, content int) *settledPrefix {
	kept := opened.fence.body.kept
	lines := opened.fence.node.Lines()
	end := func(parsed int) int {
		if parsed == 0 {
			return content
		}
		return lines.At(parsed - 1).Stop
	}
	parsed := lines.Len()
	resume := end(parsed)
	switch {
	case resume < len(r.source):
		// The fence's lines are followed by its closing line.
		if closing := bytes.IndexByte(r.source[resume:], '\n'); closing >= 0 {
			return r.settled(resume+closing+1, opened.blocks+1, nil)
		}
	case parsed > 0 && r.source[resume-1] != '\n':
		parsed--
		resume = end(parsed)
	}
	settled := r.settled(resume, opened.blocks, r.source[line:content])
	settled.fence = &openFence{lines: kept + parsed, body: opened.fence.body}
	return settled
}

func (r *renderer) settled(end, blocks int, opening []byte) *settledPrefix {
	n := len(r.diagnostics)
	for n > 0 && r.diagnostics[n-1].Block >= blocks {
		n--
	}
	return &settledPrefix{
		look: r.look, source: r.window.through(r.source[:end]), opening: string(opening),
		blocks: blocks, diagnostics: r.diagnostics[:n:n],
	}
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
	look   *Look
	input  blockContext
	window sourceWindow
	source []byte
	fence  *codeBody
	// continued is the top-level list or quotation whose settled children this
	// render keeps.
	continued      *openContainer
	blocks         sequence[Block]
	opened         []opening
	diagnostics    []ExtensionError
	lastDefinition int // one-based top-level block containing the latest definition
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
		stack = append(stack[:0], renderAction{node: child, frame: in})
		for len(stack) > 0 && ctx.Err() == nil {
			last := len(stack) - 1
			action := stack[last]
			stack = stack[:last]
			r.recordOpening(action.node)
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

func (r *renderer) recordOpening(n ast.Node) {
	if n.Parent().Kind() == ast.KindDocument {
		r.opened = append(r.opened, opening{at: r.input.opening(n), blocks: r.blocks.len()})
	} else if top := r.opened[len(r.opened)-1].container; top != nil && n.Parent() == top.node {
		top.children = append(top.children, opening{at: r.input.opening(n), blocks: r.blocks.len()})
	}
	if n.Kind() == ast.KindLinkReferenceDefinition {
		r.lastDefinition = len(r.opened)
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
	if n.Parent().Kind() == ast.KindDocument {
		if c := r.continued; c != nil && c.rails != nil && r.continues(n) {
			// The quotation goes on from the blocks it keeps, so its blocks share
			// their mark.
			inner.rails = c.rails
		}
		r.opened[len(r.opened)-1].container = &writtenContainer{node: n, rails: inner.rails}
	}
	inner.body = r.look.Quote
	// A tight list joins only its items' own children; a quotation inside an
	// item spaces its blocks as any quotation does.
	inner.dense = false
	r.scheduleChildren(stack, n, inner)
}

func (r *renderer) list(n *ast.List, in frame, stack *[]renderAction) {
	shape, before := r.shape(n)
	if n.Parent().Kind() == ast.KindDocument {
		r.opened[len(r.opened)-1].container = &writtenContainer{node: n, shape: shape}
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

// shape is how a list's items are drawn, and before counts the items kept ahead
// of its own: a list this render continues starts with the items it keeps, and
// is loose if they are or its own items are.
func (r *renderer) shape(n *ast.List) (shape listShape, before int) {
	// Zero is a valid ordered-list start; only unordered lists omit numbering.
	shape.start, shape.tight = max(n.Start, 0), n.IsTight
	if c := r.continued; c != nil && c.list != nil && r.continues(n) {
		before = c.list.items
		shape.start, shape.tight = c.list.shape.start, n.IsTight && !c.list.loose
	}
	// Ordinals only grow, so the last item's marker is the widest.
	shape.columns = text.Width(r.bullet(n, ordinal(shape.start, before+n.ChildCount()-1)).Text)
	return shape, before
}

// fits reports whether the children this render keeps are drawn as their
// container is now: the first block it parses continues the container, and a
// list in the shape it had.
func (r *renderer) fits(root ast.Node) bool {
	c := r.continued
	if c == nil {
		return true
	}
	switch first := root.FirstChild().(type) {
	case *ast.List:
		if c.list == nil {
			return false
		}
		shape, _ := r.shape(first)
		return shape == c.list.shape
	case *ast.Blockquote:
		return c.rails != nil
	}
	return false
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
	fence, top := n.(*ast.FencedCodeBlock)
	top = top && n.Parent().Kind() == ast.KindDocument
	body := codeBody{wrap: wrap}
	if top && r.fence != nil && r.continues(fence) {
		body = *r.fence
	}
	body = r.lines(body, lines)
	if top {
		r.opened[len(r.opened)-1].fence = &writtenFence{node: fence, body: body}
	}
	r.push(Block{body: body}, in)
}

// continues reports whether a block is the top-level block whose kept part this
// render continues: the first block it parses.
func (r *renderer) continues(n ast.Node) bool {
	return n.PreviousSibling() == nil && n.Parent().Kind() == ast.KindDocument
}

// lines appends lines to a code body. A block without any still shows one empty
// line.
func (r *renderer) lines(body codeBody, lines []string) codeBody {
	if len(lines) == 0 && body.lines.len() == 0 {
		lines = []string{""}
	}
	for _, line := range lines {
		body.lines.push(text.Of(line, r.look.Block))
	}
	return body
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
		r.diagnostics = append(r.diagnostics, ExtensionError{Block: r.blockIndex(in), Extension: kind, Info: info, Err: err})
	}
	if child == nil {
		r.push(Block{body: r.lines(codeBody{wrap: kind != DisplayMath}, lines)}, in)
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
