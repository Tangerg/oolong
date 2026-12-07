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
	r := &renderer{
		look: look, source: kept.source(normalized), tail: kept.tail, fence: kept.fence, continued: kept.container,
		blocks: kept.blocks, diagnostics: kept.diagnostics,
	}
	references := gparser.NewContext()
	root, err := parse(r.source, references)
	if err != nil {
		return nil, err
	}
	if kept.tail > 0 && len(references.References()) > 0 || !r.fits(root) {
		// A definition can resolve a reference in any block, kept ones included,
		// and kept items are drawn for the shape of their list.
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
	if err := snapshot.carry(ctx, kept.layout, kept.blocks.len()); err != nil {
		return nil, joinDiagnostics(r.diagnostics, err)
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
	// source runs through the line that opened the first unsettled block, or
	// through the last ended line of an open fence. A longer source that starts
	// with it made the same block decisions up to there.
	source string
	// tail is where that opening line starts. The settled blocks and their
	// diagnostics all come from source before it.
	tail        int
	blocks      int
	diagnostics []*ExtensionError
	// fence is set when the first unsettled block is an open fence, and
	// container when it is a child of a top-level list or quotation whose earlier
	// children are settled.
	fence     *openFence
	container *openContainer
}

// openFence is a top-level fenced code block shown as written that the source
// has not closed. Every line of it that has ended stays its line whatever
// follows, so a later render keeps them and parses the fence's opening line,
// head bytes from tail, followed by only the source after them.
type openFence struct {
	head, lines int
	body        codeBody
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

// kept is what a render takes over from an earlier snapshot.
type kept struct {
	tail        int
	blocks      sequence[Block]
	diagnostics []*ExtensionError
	layout      *documentLayout
	fence       *keptFence
	container   *openContainer
}

// keptFence is an open fence's ended lines and where the source after them
// resumes.
type keptFence struct {
	head, resume int
	body         codeBody
}

func (d *Snapshot) keep(normalized string, look *Look) kept {
	if d == nil || d.settled == nil || d.settled.look != look || !strings.HasPrefix(normalized, d.settled.source) {
		return kept{}
	}
	s := d.settled
	// Clipped, so the tail's diagnostics are appended to a copy, not into d's.
	k := kept{
		tail: s.tail, blocks: d.blocks.prefix(s.blocks), diagnostics: slices.Clip(s.diagnostics),
		layout: d.layout.Load(), container: s.container,
	}
	if f := s.fence; f != nil {
		body := codeBody{lines: f.body.lines.prefix(f.lines), wrap: f.body.wrap, grew: k.layout.code(s.blocks), kept: f.lines}
		k.fence = &keptFence{head: f.head, resume: len(s.source), body: body}
	}
	return k
}

// source is what a render parses: the source from tail on, without the lines
// of an open fence it keeps.
func (k kept) source(normalized string) []byte {
	if k.fence == nil {
		return []byte(normalized[k.tail:])
	}
	opening, rest := normalized[k.tail:k.tail+k.fence.head], normalized[k.fence.resume:]
	return append(append(make([]byte, 0, len(opening)+len(rest)), opening...), rest...)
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
	// tabbed is set for a quotation parsed from source where a tab follows a
	// '>'. goldmark can place a block after a tab that follows a quotation
	// marker as far right as the tab reaches, past the end of its line, so the
	// positions of its blocks are unknown.
	tabbed bool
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
// it. A reference definition does reach back, and settle is not asked then. The
// children of a top-level list or quotation settle likewise.
func (r *renderer) settle(normalized string) *settledPrefix {
	i, line, end := lastEnded(normalized, r.opened)
	switch {
	case i < 0:
		return nil
	case r.opened[i].fence != nil:
		return r.settleFence(normalized, r.opened[i], line, end)
	case r.opened[i].container != nil:
		return r.settleChildren(normalized, r.opened[i], line, end)
	}
	return r.settled(normalized[:end], line, r.opened[i].blocks)
}

// lastEnded finds the last of openings whose opening line has ended, the line
// it starts and the end of that line, or none when a position is unknown.
func lastEnded(normalized string, openings []opening) (i, line, end int) {
	if slices.ContainsFunc(openings, func(o opening) bool { return o.at < 0 }) {
		return -1, 0, 0
	}
	for i = len(openings) - 1; i >= 0; i-- {
		start := openings[i].at
		newline := strings.IndexByte(normalized[start:], '\n')
		if newline < 0 {
			continue
		}
		line = strings.LastIndexByte(normalized[:start], '\n') + 1
		// A table keeps the position of the paragraph it was cut from, so every
		// block opened on this line belongs to the tail.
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
func (r *renderer) settleChildren(normalized string, opened opening, line, end int) *settledPrefix {
	c := opened.container
	continued := r.continued != nil && r.continues(c.node)
	i, childLine, childEnd := lastEnded(normalized, c.children)
	if i < 0 {
		// Without the positions of its children, the container's own line stands
		// for its first child's, the one a continued container goes on from.
		i, childLine, childEnd = 0, line, end
	}
	if i == 0 && !continued {
		// With no child settled there is nothing to continue. Settled as any
		// block, a list holds no later render to its shape, which would draw the
		// earlier blocks again when it changes.
		return r.settled(normalized[:end], line, opened.blocks)
	}
	blocks := opened.blocks
	if i > 0 {
		blocks = c.children[i].blocks
	}
	settled := r.settled(normalized[:childEnd], childLine, blocks)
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
func (r *renderer) settleFence(normalized string, opened opening, line, content int) *settledPrefix {
	// A continued fence's parsed lines follow the lines it kept.
	first, kept := content, 0
	if r.fence != nil && r.continues(opened.fence.node) {
		first, kept = r.fence.resume, r.fence.body.kept
	}
	lines := opened.fence.node.Lines()
	end := func(parsed int) int {
		if parsed == 0 {
			return first
		}
		return r.offset(lines.At(parsed - 1).Stop)
	}
	parsed := lines.Len()
	resume := end(parsed)
	switch {
	case resume < len(normalized):
		// The fence's lines are followed by its closing line.
		if closing := strings.IndexByte(normalized[resume:], '\n'); closing >= 0 {
			return r.settled(normalized[:resume+closing+1], resume+closing+1, opened.blocks+1)
		}
	case parsed > 0 && normalized[resume-1] != '\n':
		parsed--
		resume = end(parsed)
	}
	settled := r.settled(normalized[:resume], line, opened.blocks)
	settled.fence = &openFence{head: content - line, lines: kept + parsed, body: opened.fence.body}
	return settled
}

func (r *renderer) settled(source string, tail, blocks int) *settledPrefix {
	var diagnostics []*ExtensionError
	for _, diagnostic := range r.diagnostics {
		if diagnostic.Block < blocks {
			diagnostics = append(diagnostics, diagnostic)
		}
	}
	return &settledPrefix{look: r.look, source: source, tail: tail, blocks: blocks, diagnostics: diagnostics}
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
	// source is the normalized source from tail on, less the lines it keeps of
	// an open fence; parser offsets address it.
	source []byte
	tail   int
	fence  *keptFence
	// continued is the top-level list or quotation whose settled children this
	// render keeps.
	continued   *openContainer
	blocks      sequence[Block]
	opened      []opening
	diagnostics []*ExtensionError
}

// position is where a block starts in the normalized source, or negative when
// the parser does not know.
func (r *renderer) position(n ast.Node) int {
	if at := n.Pos(); at >= 0 {
		return r.offset(at)
	}
	return -1
}

// offset is where a parser offset falls in the normalized source.
func (r *renderer) offset(at int) int {
	if r.fence != nil && at >= r.fence.head {
		return r.fence.resume + at - r.fence.head
	}
	return r.tail + at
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
		r.opened = append(r.opened, opening{at: r.position(child), blocks: r.blocks.len()})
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
	if top := r.opened[len(r.opened)-1].container; top != nil && n.Parent() == top.node {
		at := -1
		if !top.tabbed {
			at = r.position(n)
		}
		top.children = append(top.children, opening{at: at, blocks: r.blocks.len()})
	}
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
	case *ast.HTMLBlock:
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
		r.opened[len(r.opened)-1].container = &writtenContainer{
			node: n, rails: inner.rails, tabbed: bytes.Contains(r.source, []byte(">\t")),
		}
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
		body = r.fence.body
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
		r.diagnostics = append(r.diagnostics, &ExtensionError{Block: r.blockIndex(in), Extension: kind, Info: info, Err: err})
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
