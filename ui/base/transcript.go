package base

import (
	"cmp"
	"errors"
	"image"
	"iter"
	"strings"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/persistent"
	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/scene"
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
	// With local retention and a positive KeepCompleted, zero MaxItems allows
	// unlimited outstanding work. Otherwise zero uses the default budget.
	// A hard limit must leave room for one more reference.
	KeepCompleted int
	MaxItems      int
	// Keys of nil uses [DefaultScrollKeys].
	Keys *keymap.Map
}

// Transcript owns retained references and reading behavior. Content semantics
// stay in StreamDocument; permanent-output responsibility moves only after the
// publisher accepts an immutable capture. Layout is a scene-owned projection.
// Commands belong to the UI owner and reject mutation during scene presentation
// or content capture. Revision and row counters panic rather than wrap identities.
// Construct it with [NewTranscript]. A Transcript must not be copied after first use.
type Transcript struct {
	namespace       *byte // Does not retain content when an endpoint outlives the transcript.
	search          transcriptSearch
	policy          transcriptPolicy
	keys            *Bindings
	closed          bool
	entries         fifo.Queue[*TranscriptItem]
	next            BlockID
	startRow        int
	revision        uint64
	firstChange     BlockID // the committed layout still places every earlier block
	stopPublication func()
	element         scene.Element
	scroll          Scroll
	selection       Selection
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

func (c TranscriptConfig) itemLimit() int {
	if c.Publisher == nil && c.KeepCompleted > 0 {
		return c.MaxItems
	}
	return cmp.Or(c.MaxItems, defaultTranscriptItems)
}

// Validate reports whether the retention settings depend on each other
// consistently, for settings that come from outside the program.
func (c TranscriptConfig) Validate() error {
	if c.MaxItems < 0 || c.KeepCompleted < 0 {
		return errors.New("base: invalid transcript configuration")
	}
	if limit := c.itemLimit(); limit > 0 && c.KeepCompleted >= limit {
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
	t := &Transcript{namespace: new(byte), next: 1, policy: transcriptPolicy{
		gesture: cfg.Gesture, retired: cfg.Retired, name: strings.Clone(cfg.Name), publisher: cfg.Publisher,
		publishPartial: cfg.PublishPartial, keepCompleted: cfg.KeepCompleted, maxItems: cfg.itemLimit(),
	}}
	open := func() bool { return !t.closed }
	t.element = scene.NewElement(scene.ElementConfig{
		Key:       cfg.Key,
		Enabled:   open,
		Focusable: always,
		Content:   func() scene.ContentVersion { return scene.ContentVersion{Revision: t.ContentRevision()} },
		Semantics: func() scene.Semantic {
			availability := scene.ContentLive
			if t.closed {
				availability = scene.ContentRetired
			}
			return scene.Semantic{Role: scene.RoleDocument, Name: t.policy.name, Availability: availability}
		},
		Handle:  t.handleEvent,
		Actions: []scene.ActionBinding{t.scroll.action("Scroll document", nil)},
		Paint: func(frame scene.Frame) {
			view := t.StageWindow(frame)
			view.Content.Draw(frame.Sub(view.Header).View, view.HeaderFrom)
			view.Content.Draw(view.Body, view.BodyFrom)
		},
	})
	t.scroll.element = t.element
	t.scroll.place = func(target any, from scrollGeometry) scrollGeometry {
		return t.placeTarget(t.retained(), target, from)
	}
	t.scroll.ToBottom()
	t.selection.element = t.element
	t.sticky.element = t.element
	t.keys = newBindings(bindingsConfig{element: t.element, keys: cfg.Keys, defaults: scrollKeys, do: t.Do, live: open})
	if t.policy.publisher != nil {
		t.stopPublication = t.policy.publisher.Subscribe(t.RetryPublication)
	}
	return t
}

func (t *Transcript) assertMutable() {
	if err := t.element.CheckMutation(); err != nil {
		panic(err)
	}
	if t.closed {
		panic("base: transcript is closed")
	}
}

// changed advances the content revision for a change to the blocks from id on.
func (t *Transcript) changed(id BlockID) {
	if t.geometry.Value().key.revision != t.revision {
		id = min(id, t.firstChange)
	}
	t.firstChange = id
	t.revision++
	t.search = transcriptSearch{}
	t.element.Invalidate()
}

func (t *Transcript) Element() scene.Element { return t.element }

// Bindings reads [DefaultScrollKeys] until a map is set. A closed transcript answers no
// key.
func (t *Transcript) Bindings() *Bindings { return t.keys }

// Scroll returns the owned reading-intent controller, not a copy of its current projection.
func (t *Transcript) Scroll() *Scroll { return &t.scroll }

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
	if t.Item(id) == nil {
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
	scrolled := t.scroll.show(next)
	if t.setCurrent(next) || scrolled {
		t.element.Invalidate()
	}
	return true
}

// Visible returns the first and last retained body blocks under current scroll
// intent, inclusive, or two zeroes when the body has no visible blocks.
func (t *Transcript) Visible() (BlockID, BlockID) {
	l, at := t.retained(), t.scroll.resolved()
	window := t.viewport(l, at.offset, at.window)
	first, end := l.Visible(window.bodyFrom(), at.window-window.pinned.Rows)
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

// Bodies yields what every retained item shows, oldest first. It is nil for a
// document that has not been prepared yet.
func (t *Transcript) Bodies() iter.Seq[grid.Drawable] {
	return func(yield func(grid.Drawable) bool) {
		for item := range t.entries.Values() {
			if !yield(item.Body()) {
				return
			}
		}
	}
}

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
	t.changed(item.id)
	t.retryAfter(item)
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
	item := t.Item(id)
	if item == nil {
		return false
	}
	passive, ok := item.source.(passiveContent)
	if !ok || !passive.pending {
		return false
	}
	passive.pending = false
	item.source = passive
	t.accept(item, passive.Current())
	return true
}

// Item returns the retained reference for id, or nil. A reference held by
// the caller keeps its receipt after it leaves the transcript.
func (t *Transcript) Item(id BlockID) *TranscriptItem {
	return t.ItemAt(t.BlockIndex(id))
}

// ItemAt returns the retained reference at a zero-based display index, or nil.
func (t *Transcript) ItemAt(index int) *TranscriptItem {
	if index < 0 || index >= t.Len() {
		return nil
	}
	return t.entries.At(index)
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
	item := t.Item(id)
	if item == nil {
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
		t.changed(item.id)
	} else {
		t.element.Invalidate()
	}
	t.retryAfter(item)
}

// Close disconnects subscriptions and releases retained references; it does not cancel accepted publications.
// It panics if called during content capture, scene presentation or an uncommitted scene frame.
func (t *Transcript) Close() {
	if t.closed {
		return
	}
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
	t.keys.reset(nil)
	t.selection.clear()
	t.sticky.setBlocks(nil)
	// Close must release its projections even if no later frame is painted.
	t.geometry = scene.Snapshot[TranscriptLayout]{}
	t.presentation = scene.Snapshot[transcriptPresentation]{}
	t.changed(t.next)
}

// RevealBlock brings a retained item into view, reporting whether id is retained. The
// next frame finds the item in its own layout, so nothing that happens before it, such
// as a resize or a revision above the item, can leave the request pointing elsewhere.
// A request made before the first frame decides what that frame shows.
func (t *Transcript) RevealBlock(id BlockID) bool {
	t.assertMutable()
	if t.Item(id) == nil {
		return false
	}
	t.scroll.publish(t.scroll.show(id))
	return true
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
	return t.ItemAt(t.Len() - 1).Body()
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
	state := TranscriptLayout{key: key, start: t.startRow, first: t.FirstBlock()}
	blocks := new(persistent.Builder[placed])
	top := t.startRow
	if previous.Width() == width && previous.first == state.first {
		blocks = previous.blocks.Keep(min(int(t.firstChange-state.first), previous.blocks.Len())) //nolint:gosec // G115: no block before the first retained one can change.
		if n := blocks.Len(); n > 0 {
			last := previous.blocks.At(n - 1)
			top = last.top + last.height
		}
	}
	for i := blocks.Len(); i < t.entries.Len(); i++ {
		item := t.entries.At(i)
		placement := previous.measure(item, width)
		if placement.mapping == nil {
			placement.mapping = previous.mapText(item.id, placement, width)
		}
		placement.top = top
		top = transcriptRowEnd(top, placement.height)
		blocks.Append(placement)
	}
	state.blocks = blocks.Sequence()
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
func (t *Transcript) offsetForBodyRow(content TranscriptLayout, row, height int) int {
	low, high := 0, min(layout.Remaining(row, content.StartRow()), layout.Remaining(content.Height(), height))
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

// offsetKeeping puts a body row back below the rows that covered it. Furniture that
// changed height with a reflow needs the new boundary of the visible body instead.
func (t *Transcript) offsetKeeping(content TranscriptLayout, row, covered, height int) int {
	offset := min(layout.Remaining(row, content.StartRow(), covered), layout.Remaining(content.Height(), height))
	if t.viewport(content, offset, height).bodyFrom() == row {
		return offset
	}
	return t.offsetForBodyRow(content, row, height)
}

// placeTarget scrolls the least that shows target in content, below a pinned header.
// Text that content no longer holds leaves the reader where they were.
func (t *Transcript) placeTarget(content TranscriptLayout, target any, from scrollGeometry) scrollGeometry {
	var first, last int
	switch target := target.(type) {
	case scrollRows:
		first, last = layout.Sum(content.StartRow(), target.first), layout.Sum(content.StartRow(), target.last)
	case BlockID:
		top, height, ok := content.Extent(max(target, t.FirstBlock()))
		if !ok {
			// An item added since this layout follows everything in it.
			top = content.EndRow()
		}
		first, last = top, layout.Sum(top, max(height-1, 0))
	case matchTarget:
		var ok bool
		if first, last, ok = target.rowsIn(content); !ok {
			return from
		}
	case ReadingAnchor:
		from.offset = t.offsetKeeping(content, content.rowOf(target.Point), max(target.ViewportOffset, 0), from.window)
		return from
	default:
		return from
	}
	from.revealRange(t.offsetForBodyRow(content, first, from.window), last-content.StartRow())
	return from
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
	if t.Item(target) == nil || anchor.Point.Position.Affinity.Validate() != nil {
		return false
	}
	anchor.Point = TextPoint{Content: target, Position: anchor.Point.Position}
	t.scroll.publish(t.scroll.show(anchor))
	return true
}

// StageWindow composes layout, reading anchor, sticky header and pointer mapping into one frame candidate.
// It has the same frame-owner and panic contract as Stage.
func (t *Transcript) StageWindow(frame scene.Frame) TranscriptView {
	width, height := frame.Size()
	old, now := t.geometry.Value(), t.scroll.standing()
	state := t.Stage(frame, width)
	scroll := t.scroll.stage(frame, state.Height(), height, func(target any, from scrollGeometry) scrollGeometry {
		return t.placeTarget(state, target, from)
	})
	// Content that changed above the reader, a reflow and a retired prefix all move
	// rows; the text the reader was looking at must not move with them.
	if old.key != state.key && !now.following {
		if id, row, covered, ok := t.readingRow(now.from); ok {
			if at, valid := state.rowFrom(old, id, row); valid {
				scroll.Anchor(t.offsetKeeping(state, at, covered, height))
			}
		}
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
