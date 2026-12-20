package base

import (
	"cmp"
	"errors"
	"image"
	"strings"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/fifo"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// ErrTranscriptCapacity refuses another retained reference without discarding existing content.
var ErrTranscriptCapacity = errors.New("base: transcript item budget exhausted")

// errNilContent refuses absent content, which a transcript could neither measure nor draw.
var errNilContent = errors.New("base: transcript content is nil")

// ErrNotRetained refuses an identity the transcript no longer holds or never issued.
// Publication can retire an item before its owner revises it, so callers of a
// publishing transcript should expect it.
var ErrNotRetained = errors.New("base: transcript item is not retained")

// BlockID is a stable, never-reused identity within one transcript; zero identifies no item.
type BlockID uint64

// TranscriptPublisher admits complete content and notifies the UI owner when progress
// may allow a refused prefix to resume. Only successful admission transfers the content.
// Return [publication.ErrCapacity] or [publication.ErrLayoutNotReady] directly to wait.
// Use a stable, comparable error for an unchanged refusal on successive attempts.
// Subscribe follows [publication.Publisher.Subscribe]'s deferred notification contract:
// the consumer holds a read-only borrow until it can settle the returned receipt.
type TranscriptPublisher interface {
	TryPublish(body grid.Drawable) (publication.Receipt, error)
	Subscribe(fn func()) func()
}

const defaultTranscriptItems = 64

// TranscriptConfig combines reading policy, bounded retention and an optional publication owner.
// A Publisher transfers completed items to permanent output. Without one,
// a positive KeepCompleted retires the surplus of the settled prefix locally.
type TranscriptConfig struct {
	// Gesture runs on the UI owner once a primary gesture completes.
	Gesture func(TranscriptGesture)
	// Retired runs once per removed identity, including on Close. It may release
	// host resources but must not mutate this transcript.
	Retired   func(BlockID)
	Key       string
	Name      string
	Publisher TranscriptPublisher
	// PublishPartial permits terminal failures too. A failed document with no
	// body transfers an empty capture while its item retains the failure cause.
	PublishPartial bool
	// KeepCompleted retains this many trailing items of the complete leading run.
	// With a positive KeepCompleted, zero MaxItems leaves room for all outstanding
	// work. A nonzero hard limit must leave room for one more reference.
	KeepCompleted int
	MaxItems      int
	Keys          *keymap.Map
}

// Transcript owns retained references and reading behavior. Content semantics
// stay in StreamDocument; permanent-output responsibility moves only after the
// publisher accepts an immutable capture. Layout is a scene-owned projection.
// Commands belong to the UI owner and reject mutation during scene presentation
// or content capture. Revision and row counters panic rather than wrap identities.
// A Transcript must not be copied after first use.
type Transcript struct {
	namespace       *byte // Does not retain content when an endpoint outlives the transcript.
	search          transcriptSearch
	policy          transcriptPolicy
	keys            keyBinding
	closed          bool
	entries         fifo.Queue[*TranscriptItem]
	next            BlockID
	startRow        int
	revision        uint64
	stopPublication func()
	element         scene.Element
	scroll          Scroll
	restore         struct {
		request *scrollRange
		anchor  ReadingAnchor
	}
	selection Selection
	// current is the item the reader acts on. Retention can retire it; Current reads
	// the oldest retained item in its place, so retirement needs no second update.
	current BlockID

	sticky       Sticky
	geometry     scene.Snapshot[TranscriptLayout]
	presentation scene.Snapshot[transcriptPresentation]
}

// transcriptPolicy is the configuration a transcript keeps. Its key belongs to
// the element and its key map to the binding, so neither is retained here. A
// publisher is present exactly when the transcript publishes completed items.
type transcriptPolicy struct {
	gesture        func(TranscriptGesture)
	retired        func(BlockID)
	name           string
	publisher      TranscriptPublisher
	publishPartial bool
	keepCompleted  int
	maxItems       int
}

// itemBudget is a configured item budget, with zero selecting the default.
func itemBudget(configured int) int { return cmp.Or(configured, defaultTranscriptItems) }

// Validate reports whether the retention settings depend on each other
// consistently, for settings that come from outside the program.
func (c TranscriptConfig) Validate() error {
	if c.MaxItems < 0 || c.KeepCompleted < 0 {
		return errors.New("base: invalid transcript configuration")
	}
	limit := c.MaxItems
	if limit == 0 && c.Publisher != nil {
		limit = itemBudget(0)
	}
	if limit > 0 && c.KeepCompleted >= limit {
		return errors.New("base: recent completion retention requires space for new content")
	}
	if c.Publisher == nil {
		if c.PublishPartial {
			return errors.New("base: publication settings require a publisher")
		}
		return nil
	}
	if identity.IsNil(c.Publisher) {
		return errors.New("base: transcript publisher is a nil implementation")
	}
	return nil
}

// NewTranscript creates one stable scene element. It panics for a configuration
// [TranscriptConfig.Validate] refuses.
func NewTranscript(cfg TranscriptConfig) *Transcript {
	if err := cfg.Validate(); err != nil {
		panic(err)
	}
	t := &Transcript{
		policy: transcriptPolicy{
			gesture: cfg.Gesture, retired: cfg.Retired, name: strings.Clone(cfg.Name), publisher: cfg.Publisher,
			publishPartial: cfg.PublishPartial, keepCompleted: cfg.KeepCompleted, maxItems: cfg.MaxItems,
		},
		keys: keyBinding{current: cfg.Keys},
	}
	t.initializeAs(strings.Clone(cfg.Key))
	return t
}

// initialize prepares a zero Transcript on first use, which has no element key.
func (t *Transcript) initialize() { t.initializeAs("") }

func (t *Transcript) initializeAs(key string) {
	if !t.element.IsZero() {
		return
	}
	t.namespace = new(byte)
	if t.policy.publisher != nil || t.policy.keepCompleted == 0 {
		t.policy.maxItems = itemBudget(t.policy.maxItems)
	}
	t.next = 1
	t.scroll.ToBottom()
	t.element = scene.NewElement(scene.ElementConfig{
		Key:       key,
		Enabled:   func() bool { return !t.closed },
		Focusable: func() bool { return true },
		Content:   func() scene.ContentVersion { return scene.ContentVersion{Revision: t.ContentRevision()} },
		Semantics: func() scene.Semantic {
			availability := scene.ContentLive
			if t.closed {
				availability = scene.ContentRetired
			}
			return scene.Semantic{Role: scene.RoleDocument, Name: t.policy.name, Availability: availability}
		},
		Handle:  t.handle,
		Actions: []scene.ActionBinding{t.scroll.action("Scroll document", nil)},
		Paint: func(frame scene.Frame) {
			view := t.StageWindow(frame)
			view.Content.Draw(frame.Sub(view.Header).View, view.HeaderFrom)
			view.Content.Draw(view.Body, view.BodyFrom)
		},
	})
	t.scroll.element = t.element
	t.selection.element = t.element
	t.sticky.element = t.element
	t.keys.attach(t.element)
	if t.policy.publisher != nil {
		t.stopPublication = t.policy.publisher.Subscribe(t.RetryPublication)
	}
}

func (t *Transcript) assertMutable() {
	t.initialize()
	if err := t.element.CheckMutation(); err != nil {
		panic(err)
	}
	if t.closed {
		panic("base: transcript is closed")
	}
}

func (t *Transcript) changed() {
	t.revision++
	t.search = transcriptSearch{}
	t.element.Invalidate()
}

func (t *Transcript) Element() scene.Element { t.initialize(); return t.element }

// Scroll returns the owned reading-intent controller, not a copy of its current projection.
func (t *Transcript) Scroll() *Scroll { t.initialize(); return &t.scroll }

// KeysFor is what the effective key map binds to action, defaults included.
func (t *Transcript) KeysFor(action keymap.Action) []input.Keys {
	return t.keys.bound(scrollKeys, action)
}

// Current is the item commands act on, such as the one a copy reads, and whether
// there is one. Retention retires the oldest items first; when it retires the
// current one, the oldest item still retained becomes current.
func (t *Transcript) Current() (BlockID, bool) {
	if t.current == 0 || t.entries.Len() == 0 {
		return 0, false
	}
	return max(t.current, t.FirstBlock()), true
}

// ClearCurrent leaves the reading position and text selection intact. The
// next navigation step starts in the visible window.
func (t *Transcript) ClearCurrent() {
	t.assertMutable()
	if t.setCurrent(0) {
		t.element.Invalidate()
	}
}

// SetCurrent makes a retained item current, reporting whether id is retained. It
// does not scroll; [Transcript.RevealBlock] does. It panics if the transcript is
// closed or its scene forbids model mutation.
func (t *Transcript) SetCurrent(id BlockID) bool {
	t.assertMutable()
	if _, ok := t.retained(id); !ok {
		return false
	}
	if t.setCurrent(id) {
		t.element.Invalidate()
	}
	return true
}

func (t *Transcript) setCurrent(id BlockID) bool {
	changed := t.current != id
	t.current = id
	return changed
}

// Do moves the current item for SelectPrev, SelectNext, SelectFirst and SelectLast,
// revealing where it lands, and scrolls for the scroll actions. A step with no
// current item lands on what the reader can see: SelectPrev on the last item in
// view and SelectNext on the first, or on the last and first item before any frame.
// Like RevealBlock, navigation panics if reaching its target exceeds the row space.
func (t *Transcript) Do(action keymap.Action) bool {
	t.assertMutable()
	if t.entries.Len() == 0 {
		return t.scroll.Do(action)
	}
	first, last := t.FirstBlock(), t.entries.At(t.entries.Len()-1).id
	current, ok := t.Current()
	shownFirst, shownLast := t.inView(first, last)
	var next BlockID
	switch action {
	case SelectPrev:
		next = shownLast
		if ok {
			next = max(current-1, first)
		}
	case SelectNext:
		next = shownFirst
		if ok {
			next = min(current+1, last)
		}
	case SelectFirst:
		next = first
	case SelectLast:
		next = last
	default:
		return t.scroll.Do(action)
	}
	_, scrolled := t.revealBlock(next)
	if t.setCurrent(next) || scrolled {
		t.element.Invalidate()
	}
	return true
}

// Visible returns the first and last retained body blocks under current scroll
// intent, inclusive, or two zeroes when the body has no visible blocks.
func (t *Transcript) Visible() (BlockID, BlockID) {
	l := t.Layout()
	s := t.scroll.resolved()
	window := t.viewport(l, layout.Sum(s.offset, t.startRow-l.StartRow()), s.window)
	first, end := l.Visible(window.bodyFrom(), s.window-window.pinned.Rows)
	if first >= end {
		return 0, 0
	}
	return first, end - 1
}

// inView is the retained span the last presented frame showed in its body, or the
// whole retained span before a frame has shown any of it.
func (t *Transcript) inView(first, last BlockID) (BlockID, BlockID) {
	shown := t.presentation.Value()
	from, end := shown.layout.Visible(shown.bodyFrom, shown.body.Dy())
	if end <= from || end <= first || from > last {
		return first, last
	}
	return max(from, first), min(end-1, last)
}

// Selection returns the owned logical selection shared by input, copying and appearance.
func (t *Transcript) Selection() *Selection { return &t.selection }

// Sticky returns the owned set of pinnable content identities.
func (t *Transcript) Sticky() *Sticky { return &t.sticky }

func (t *Transcript) Len() int { return t.entries.Len() }

// SetMaxItems changes the retained-reference budget without retiring content.
// A positive limit must accommodate the current entries and the retention policy.
func (t *Transcript) SetMaxItems(limit int) error {
	t.assertMutable()
	if limit <= t.policy.keepCompleted || limit < t.entries.Len() {
		return ErrTranscriptCapacity
	}
	t.policy.maxItems = limit
	return nil
}

// ContentRevision identifies the displayed collection and its accepted bodies.
// Source bytes awaiting preparation, EOF alone and width changes preserve it.
func (t *Transcript) ContentRevision() uint64 { return t.revision }

// FirstBlock is the first retained identity, or the next identity when the transcript is empty.
func (t *Transcript) FirstBlock() BlockID {
	if t.entries.Len() > 0 {
		return t.entries.At(0).id
	}
	if t.next == 0 {
		return 1
	}
	return t.next
}

// add installs one item. A source that can revise supplies subscribe, through
// which its later revisions reach the transcript; passive content has none.
func (t *Transcript) add(source itemSource, subscribe func(func(content.DocumentChange)) func()) (*TranscriptItem, error) {
	t.assertMutable()
	if t.policy.maxItems > 0 && t.entries.Len() >= t.policy.maxItems {
		return nil, ErrTranscriptCapacity
	}
	item := &TranscriptItem{id: t.next, source: source, observed: source.Current().BodyRevision}
	if subscribe != nil {
		item.cancel = subscribe(func(change content.DocumentChange) { t.accept(item, change) })
	}
	t.next++
	t.entries.Push(item)
	t.changed()
	t.RetryPublication()
	return item, nil
}

// Add takes passive content that is already final. The body must not change behind
// the transcript's back: revise it with [Transcript.Replace], and give text that is still
// arriving to AddDocument, whose document owns its revision and completion.
func (t *Transcript) Add(body grid.Drawable) (*TranscriptItem, error) {
	if grid.IsNilDrawable(body) {
		return nil, errNilContent
	}
	return t.add(passiveContent{body: body, revision: 1}, nil)
}

// AddPending appends a revisable passive block. It protects the block and
// everything after it from automatic retirement until Complete.
func (t *Transcript) AddPending(body grid.Drawable) (*TranscriptItem, error) {
	if grid.IsNilDrawable(body) {
		return nil, errNilContent
	}
	return t.add(passiveContent{body: body, revision: 1, pending: true}, nil)
}

// Complete settles a pending block and releases the protected prefix. A document
// settles through its own source. False reports an absent or nonpending block.
func (t *Transcript) Complete(id BlockID) bool {
	t.assertMutable()
	item, ok := t.retained(id)
	if !ok {
		return false
	}
	passive, ok := item.source.(passiveContent)
	if !ok || !passive.pending {
		return false
	}
	passive.pending = false
	item.source = passive
	t.RetryPublication()
	return true
}

// BlockAt returns the retained block at a zero-based display index, or zero.
func (t *Transcript) BlockAt(index int) BlockID {
	if index < 0 || index >= t.Len() {
		return 0
	}
	return t.entries.At(index).id
}

// BlockIndex returns the current display index, or -1 for an absent block.
func (t *Transcript) BlockIndex(id BlockID) int {
	first := t.FirstBlock()
	if id < first || id >= t.next {
		return -1
	}
	return int(id - first) //nolint:gosec // G115: bounded by the number of retained entries.
}

// BlockIDs returns retained identities in display order, independent of future edits.
func (t *Transcript) BlockIDs() []BlockID {
	ids := make([]BlockID, 0, t.Len())
	for item := range t.entries.Values() {
		ids = append(ids, item.id)
	}
	return ids
}

// Replace gives retained passive content a new body in place, such as a disclosure
// opening or a result arriving. Its identity, its position and the reader's place in
// the transcript all stay; a selection touching it ends, because the text it named is
// gone. Content added with AddDocument belongs to its document and is refused. A retired
// or never-issued identity returns [ErrNotRetained].
func (t *Transcript) Replace(id BlockID, body grid.Drawable) error {
	t.assertMutable()
	if grid.IsNilDrawable(body) {
		return errNilContent
	}
	item, ok := t.retained(id)
	if !ok {
		return ErrNotRetained
	}
	passive, ok := item.source.(passiveContent)
	if !ok {
		return errors.New("base: document content is revised by its document")
	}
	passive.revision++
	passive.body = body
	item.source = passive
	t.accept(item, item.content())
	return nil
}

// retained resolves an identity in O(1): identities are issued in order and leave
// only from the start, so the retained ones are exactly [FirstBlock, next).
func (t *Transcript) retained(id BlockID) (*TranscriptItem, bool) {
	index := t.BlockIndex(id)
	if index < 0 {
		return nil, false
	}
	return t.entries.At(index), true
}

// AddDocument subscribes once to source revisions, final preparation and automatic retention transitions.
func (t *Transcript) AddDocument(document *content.StreamDocument) (*TranscriptItem, error) {
	if document == nil {
		return nil, errors.New("base: transcript document is nil")
	}
	return t.add(document, document.Subscribe)
}

func (t *Transcript) accept(item *TranscriptItem, change content.DocumentChange) {
	t.assertMutable()
	if item.observed != change.BodyRevision {
		t.selection.contentChanged(item.id, uint64(change.BodyRevision))
		item.observed = change.BodyRevision
		t.changed()
	} else {
		t.element.Invalidate()
	}
	t.RetryPublication()
}

// Close disconnects subscriptions and releases retained references; it does not cancel accepted publications.
// It panics if called during content capture, scene presentation or an uncommitted scene frame.
func (t *Transcript) Close() {
	if t.closed {
		return
	}
	t.initialize()
	if err := t.element.CheckMutation(); err != nil {
		panic(err)
	}
	t.closed = true
	if t.stopPublication != nil {
		defer t.stopPublication()
		t.stopPublication = nil
	}
	for item := range t.entries.Values() {
		item.retire()
		if t.policy.retired != nil {
			t.policy.retired(item.id)
		}
	}
	t.entries.Clear()
	t.current = 0
	t.keys.Clear()
	t.selection.clear()
	t.sticky.setBlocks(nil)
	// Close must release its projections even if no later frame is painted.
	t.geometry = scene.Snapshot[TranscriptLayout]{}
	t.presentation = scene.Snapshot[transcriptPresentation]{}
	t.changed()
}

// Block resolves a currently retained identity, returning nil after retirement.
func (t *Transcript) Block(id BlockID) grid.Drawable {
	item, ok := t.retained(id)
	if !ok {
		return nil
	}
	return item.content().Body
}

// RevealBlock asks the scroll owner to bring a retained item into view. It measures
// the current content at the width last drawn, so a revision since that frame, such
// as a replacement that grew the item, is what gets revealed. It reports false for an
// identity that is not retained and before the first frame gives it a width.
// It panics if reaching the item exceeds the transcript's row space.
func (t *Transcript) RevealBlock(id BlockID) bool {
	t.assertMutable()
	ok, changed := t.revealBlock(id)
	if changed {
		t.element.Invalidate()
	}
	return ok
}

// A stale frame requires measuring current bodies under the same read barrier as paint.
func (t *Transcript) revealBlock(id BlockID) (available, changed bool) {
	committed := t.geometry.Value()
	width := committed.Width()
	if _, ok := t.retained(id); !ok || width == 0 {
		return false, false
	}
	var top, height int
	if committed.key.revision == t.revision {
		top, height, _ = committed.Extent(id)
	} else {
		top = t.startRow
		t.element.ReadOnly(func() {
			for item := range t.entries.Values() {
				block, _ := committed.measure(item, width)
				height = block.height
				end := transcriptRowEnd(top, height)
				if item.id == id {
					break
				}
				top = end
			}
		})
	}
	first := top - t.startRow
	return true, t.scroll.requestReveal(first, first+max(height-1, 0))
}

func transcriptRowEnd(top, rows int) int {
	end := layout.Sum(top, rows)
	if end-top != rows {
		panic("base: transcript row space exhausted")
	}
	return end
}

// Last returns the final retained passive result, which can be nil before its first preparation.
func (t *Transcript) Last() grid.Drawable {
	if t.entries.Len() == 0 {
		return nil
	}
	return t.entries.At(t.entries.Len() - 1).content().Body
}

// Stage pins each accepted body at this width, using its prepared layout when
// available. The chosen drawable supplies painted cells and selectable text.
// Stage measures into immutable candidate storage. It never updates content,
// scroll intention or subscriptions and a failed outer frame discards the layout.
// It panics if the cumulative row coordinates overflow int, or the frame is expired
// or has already staged this transcript projection. Its Element must be mounted in
// the frame's scene, outside a read-only projection; violations panic before measurement.
func (t *Transcript) Stage(frame scene.Frame, width int) TranscriptLayout {
	requireProjection(t.element, frame)
	width = max(width, 0)
	key := transcriptLayoutKey{owner: t.namespace, revision: t.revision, width: width}
	previous := t.geometry.Value()
	if previous.key == key {
		// Only an admitted immutable projection can be reused; an aborted frame
		// must not replace the geometry or retain a second cache of its content.
		t.geometry.Stage(frame, previous)
		return previous
	}
	state := TranscriptLayout{key: key, start: t.startRow, first: t.FirstBlock(), blocks: make([]placed, 0, t.entries.Len())}
	top := t.startRow
	for item := range t.entries.Values() {
		placement, reused := previous.measure(item, width)
		placement.top = top
		top = transcriptRowEnd(top, placement.height)
		if projector, ok := placement.block.(text.Projector); !reused && ok && placement.height > 0 {
			projected := projector.Rows(width)
			placement.mapping = newTranscriptTextMap(projected[:min(placement.height, len(projected))])
		}
		state.blocks = append(state.blocks, placement)
	}
	if len(state.blocks) > 2 {
		state.ranges = new(transcriptRangeIndex)
	}
	state.rows = top - state.start
	t.geometry.Stage(frame, state)
	return state
}

// TranscriptView is a single candidate shared by paint and pointer projection.
// The borrowed Body remains writable only during its scene Prepare call.
type TranscriptView struct {
	Content TranscriptLayout
	Body    grid.View
	// BodyFrom is an absolute content row aligned with Body's first local row.
	// The Scroll offset instead addresses the full viewport, including its overlay.
	BodyFrom   int
	Header     image.Rectangle
	HeaderFrom int
	Pinned     Pinned
}

// VisibleBlock clips a retained block to the visible body, excluding sticky
// headers. The rectangle uses Body coordinates and is empty off screen.
func (v TranscriptView) VisibleBlock(id BlockID) image.Rectangle {
	top, height, ok := v.Content.Extent(id)
	if !ok {
		return image.Rectangle{}
	}
	return grid.Area(0, top-v.BodyFrom, v.Content.Width(), height).Intersect(v.Body.Visible())
}

// Sticky furniture covers part of the full scroll viewport; it never changes the
// scroll range or page size. BodyFrom skips exactly the rows that the overlay hides.
type transcriptViewport struct {
	viewportFrom int
	pinned       Pinned
	headerFrom   int
}

func (t *Transcript) viewport(content TranscriptLayout, offset, height int) transcriptViewport {
	window := transcriptViewport{viewportFrom: content.StartRow() + offset}
	pinned, ok := t.sticky.At(content, window.viewportFrom, height)
	if !ok || pinned.Rows >= height {
		return window
	}
	window.pinned = pinned
	if top, _, exists := content.Extent(pinned.Block); exists {
		window.headerFrom = top + pinned.ClipTop
	}
	return window
}

func (v transcriptViewport) bodyFrom() int { return layout.Sum(v.viewportFrom, v.pinned.Rows) }

// Body starts stay ordered as the viewport advances, including collapsed and
// pushed headers. Their inverse gives reveal and reflow the latest offset whose
// visible body has not passed the requested row, without duplicating Sticky's
// geometry policy. Scroll remains the sole position owner.
func (t *Transcript) offsetForBodyRow(content TranscriptLayout, relativeRow, height int) int {
	row := layout.Sum(content.StartRow(), max(relativeRow, 0))
	low, high := 0, min(max(relativeRow, 0), layout.Remaining(content.Height(), height))
	for low < high {
		middle := high - (high-low)/2
		if t.viewport(content, middle, height).bodyFrom() <= row {
			low = middle
		} else {
			high = middle - 1
		}
	}
	return low
}

// RestoreReading positions the mapped target block at the logical point of
// anchor. The caller establishes the correspondence across transcripts. A zero
// anchor requests the start of target. FollowingEnd ignores target. Only an
// admitted nonempty window consumes the request. Manual scrolling supersedes it.
func (t *Transcript) RestoreReading(anchor ReadingAnchor, target BlockID) bool {
	t.assertMutable()
	if anchor.FollowingEnd {
		t.scroll.ToBottom()
		return true
	}
	if _, ok := t.retained(target); !ok || anchor.Point.Position.Affinity.Validate() != nil {
		return false
	}
	t.scroll.toTop()
	t.scroll.requestReveal(0, 0)
	anchor.Point = TextPoint{Content: target, Position: anchor.Point.Position}
	t.restore.request, t.restore.anchor = t.scroll.reveal, anchor
	t.element.Invalidate()
	return true
}

func (t *Transcript) restoreOffset(state TranscriptLayout, height int) int {
	block, ok := state.placed(t.restore.anchor.Point.Content)
	if !ok {
		return 0
	}
	row := block.top
	if block.mapping != nil {
		row += block.mapping.caret(t.restore.anchor.Point.Position).Y
	}
	relative := row - state.StartRow()
	offset := layout.Remaining(relative, max(t.restore.anchor.ViewportOffset, 0))
	if t.viewport(state, offset, height).bodyFrom() == row {
		return offset
	}
	return t.offsetForBodyRow(state, relative, height)
}

// StageWindow composes layout, reading anchor, sticky header and pointer mapping into one frame candidate.
// It has the same frame-owner and panic contract as Stage.
func (t *Transcript) StageWindow(frame scene.Frame) TranscriptView {
	width, height := frame.Size()
	state := t.Stage(frame, width)
	scroll := t.scroll.Stage(frame, state.Height(), height)
	// Content that changed above the reader, a reflow and a retired prefix all move
	// rows; the text the reader was looking at must not move with them.
	if old := t.geometry.Value(); scroll.reveal == nil && old.key != state.key {
		if anchor, ok := t.ReadingAnchor(); ok && !anchor.FollowingEnd {
			if at, valid := state.Caret(anchor.Point); valid {
				relativeRow := at.Row - state.StartRow()
				scroll.Anchor(relativeRow - anchor.ViewportOffset)
				// Preserve an attainable screen offset during push-off. Reflowed
				// furniture otherwise needs the new visible-body boundary.
				if t.viewport(state, scroll.Offset(), height).bodyFrom() != at.Row {
					scroll.Anchor(t.offsetForBodyRow(state, relativeRow, height))
				}
			}
		}
	}
	if reveal := scroll.reveal; reveal != nil && reveal == t.restore.request {
		value := scroll.staged.Value()
		value.geometry.offset = t.restoreOffset(state, height)
		value.geometry.clamp()
		scroll.staged.Set(value)
	} else if first, last, ok := t.matchRows(state); ok {
		scroll.Reveal(t.offsetForBodyRow(state, first, height), last)
	} else if reveal != nil {
		first, last := min(reveal.first, reveal.last), max(reveal.first, reveal.last)
		scroll.Reveal(t.offsetForBodyRow(state, first, height), last)
	}
	window := t.viewport(state, scroll.Offset(), height)
	body := grid.Area(0, window.pinned.Rows, width, layout.Remaining(height, window.pinned.Rows))
	view := TranscriptView{
		Content: state, Body: frame.Sub(body).View, BodyFrom: window.bodyFrom(),
		Pinned: window.pinned, HeaderFrom: window.headerFrom,
	}
	if window.pinned.Visible() > 0 {
		view.Header = grid.Area(0, 0, width, window.pinned.Visible())
	}
	t.presentation.Stage(frame, transcriptPresentation{layout: state, visible: frame.Visible(), body: body, header: view.Header, bodyFrom: view.BodyFrom, headerFrom: view.HeaderFrom})
	return view
}
