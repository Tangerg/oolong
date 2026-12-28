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

// ErrTranscriptCapacity reports that the transcript already holds MaxItems items.
var ErrTranscriptCapacity = errors.New("base: transcript item budget exhausted")

var errNilContent = errors.New("base: transcript content is nil")

// ErrNotRetained reports an ID that the transcript does not hold, or no longer. In a
// publishing transcript an item can be gone before the caller changes it.
var ErrNotRetained = errors.New("base: transcript item is not retained")

// BlockID identifies an item within its transcript and is never used again. Zero is no
// item.
type BlockID uint64

// TranscriptPublisher accepts completed content. To make the transcript wait, TryPublish
// returns [publication.ErrCapacity] or [publication.ErrLayoutNotReady] itself, not wrapped.
// For any other refusal it should return the same comparable error each time. Subscribe
// works as in [publication.Publisher]: fn never runs inside TryPublish.
type TranscriptPublisher interface {
	TryPublish(body grid.Drawable) (publication.Receipt, error)
	Subscribe(fn func()) func()
}

const defaultTranscriptItems = 64

// TranscriptConfig describes a transcript. With a Publisher, completed items are handed
// over to it and leave the transcript. Without one, a positive KeepCompleted drops the
// oldest completed items.
type TranscriptConfig struct {
	// Gesture runs on the UI goroutine when a gesture with the left button is complete.
	Gesture func(TranscriptGesture)
	// Retired runs once for each item that leaves, also on Close. It must not change the
	// transcript.
	Retired   func(BlockID)
	Key       string
	Name      string
	Publisher TranscriptPublisher
	// PublishPartial also publishes items that have failed. One without a body is published
	// empty, and the item keeps the error.
	PublishPartial bool
	// KeepCompleted is how many completed items stay before the oldest may leave. MaxItems
	// limits all items and must be greater than KeepCompleted. Zero MaxItems means 64, or
	// no limit without a Publisher and with a positive KeepCompleted.
	KeepCompleted int
	MaxItems      int
	// Keys may be nil, which uses [DefaultScrollKeys].
	Keys *keymap.Map
}

// Transcript shows items below one another, follows the end, and lets the user scroll and
// select text. Use it on the UI goroutine, and do not change it while a frame is drawn or
// its content is published. Create it with [NewTranscript]. A Transcript must not be copied
// after first use.
type Transcript struct {
	id              *transcriptID
	search          transcriptSearch
	policy          transcriptPolicy
	keys            *Bindings
	closed          bool
	entries         fifo.Queue[*TranscriptItem]
	next            BlockID
	startRow        int
	revision        uint64
	firstChange     BlockID // the blocks before it have not changed since the committed layout
	stopPublication func()
	element         scene.Element
	scroll          Scroll
	selection       Selection
	// current may name an item that has left. [Transcript.Current] then returns the oldest
	// one.
	current BlockID

	sticky       Sticky
	geometry     scene.Snapshot[TranscriptLayout]
	presentation scene.Snapshot[transcriptPresentation]
}

// transcriptID identifies a transcript without keeping it alive. A [BlockID] is unique only
// within one.
type transcriptID struct{ _ byte }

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

// Validate returns an error for settings that [NewTranscript] would panic for.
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

// NewTranscript panics for a configuration that [TranscriptConfig.Validate] rejects.
func NewTranscript(cfg TranscriptConfig) *Transcript {
	if err := cfg.Validate(); err != nil {
		panic(err)
	}
	t := &Transcript{id: new(transcriptID), next: 1, policy: transcriptPolicy{
		gesture: cfg.Gesture, retired: cfg.Retired, name: strings.Clone(cfg.Name), publisher: cfg.Publisher,
		publishPartial: cfg.PublishPartial, keepCompleted: cfg.KeepCompleted, maxItems: cfg.itemLimit(),
	}}
	open := func() bool { return !t.closed }
	t.element = scene.NewElement(scene.ElementConfig{
		Key:       cfg.Key,
		Enabled:   open,
		Focusable: always,
		Semantics: func() scene.Semantic {
			availability := scene.ContentLive
			if t.closed {
				availability = scene.ContentRetired
			}
			return scene.Semantic{
				Role: scene.RoleDocument, Name: t.policy.name, Availability: availability,
				Content: scene.ContentVersion{Revision: t.ContentRevision()},
			}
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

// changed records that the blocks from id on have changed.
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

// Bindings uses [DefaultScrollKeys] until a map is set.
func (t *Transcript) Bindings() *Bindings { return t.keys }

func (t *Transcript) Scroll() *Scroll { return &t.scroll }

// Current returns the item that commands act on, such as copying. If it has left the
// transcript, the oldest item takes its place.
func (t *Transcript) Current() (BlockID, bool) {
	if t.current == 0 || t.entries.Len() == 0 {
		return 0, false
	}
	return max(t.current, t.FirstBlock()), true
}

// ClearCurrent keeps the scroll position and the selection. The next step starts in the
// visible part.
func (t *Transcript) ClearCurrent() {
	t.assertMutable()
	if t.setCurrent(0) {
		t.element.Invalidate()
	}
}

// SetCurrent makes an item current without scrolling, and reports whether the transcript
// holds it.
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

// Do moves the current item for [SelectPrev], [SelectNext], [SelectFirst] and [SelectLast]
// and scrolls to it. Any other action goes to the scroll position. Without a current item a
// step starts in the visible part: SelectPrev at its last item and SelectNext at its first.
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

// Visible returns the first and the last item in view below the pinned header, or zeros. It
// follows a scroll command before the next frame does.
func (t *Transcript) Visible() (BlockID, BlockID) {
	l, at := t.retained(), t.scroll.resolved()
	window := t.viewport(l, at.offset, at.window)
	first, end := l.Visible(window.bodyFrom(), at.window-window.pinned.Rows)
	if first >= end {
		return 0, 0
	}
	return first, end - 1
}

// inView goes by the last presented frame. Before one has shown any item it returns first
// and last.
func (t *Transcript) inView(first, last BlockID) (BlockID, BlockID) {
	shown := t.presentation.Value()
	from, end := shown.layout.Visible(shown.bodyFrom, shown.body.Dy())
	if end <= from || end <= first || from > last {
		return first, last
	}
	return max(from, first), min(end-1, last)
}

func (t *Transcript) Selection() *Selection { return &t.selection }

func (t *Transcript) Sticky() *Sticky { return &t.sticky }

func (t *Transcript) Len() int { return t.entries.Len() }

// Bodies yields the bodies from the oldest to the newest, with nil for a document that is
// not prepared yet.
func (t *Transcript) Bodies() iter.Seq[grid.Drawable] {
	return func(yield func(grid.Drawable) bool) {
		for item := range t.entries.Values() {
			if !yield(item.Body()) {
				return
			}
		}
	}
}

// SetMaxItems returns [ErrTranscriptCapacity] for a limit below the present number of items
// or not above KeepCompleted.
func (t *Transcript) SetMaxItems(limit int) error {
	t.assertMutable()
	if limit <= t.policy.keepCompleted || limit < t.entries.Len() {
		return ErrTranscriptCapacity
	}
	t.policy.maxItems = limit
	return nil
}

// ContentRevision changes when the items or what they show change, but not with the width.
func (t *Transcript) ContentRevision() uint64 { return t.revision }

// FirstBlock returns the oldest item, or the next ID if there are none.
func (t *Transcript) FirstBlock() BlockID {
	if t.entries.Len() > 0 {
		return t.entries.At(0).id
	}
	return t.next
}

// add gets a nil subscribe for passive content, which cannot change by itself.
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

// Add appends content that is complete. Do not change body afterwards; use
// [Transcript.Replace]. Text that is still arriving belongs in a document, see
// [Transcript.AddDocument].
func (t *Transcript) Add(body grid.Drawable) (*TranscriptItem, error) {
	if grid.IsNilDrawable(body) {
		return nil, errNilContent
	}
	return t.add(passiveContent{body: body, revision: 1}, nil)
}

// AddPending appends content that may still be replaced. It and all items behind it stay
// until [Transcript.Complete].
func (t *Transcript) AddPending(body grid.Drawable) (*TranscriptItem, error) {
	if grid.IsNilDrawable(body) {
		return nil, errNilContent
	}
	return t.add(passiveContent{body: body, revision: 1, pending: true}, nil)
}

// Complete ends the pending state of an item and reports whether it was pending. A document
// completes by itself.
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

// Item returns nil if the transcript does not hold id. An item that the caller keeps still
// gives its receipt after it has left.
func (t *Transcript) Item(id BlockID) *TranscriptItem {
	return t.ItemAt(t.BlockIndex(id))
}

// ItemAt returns the item at an index counted from the oldest one, or nil.
func (t *Transcript) ItemAt(index int) *TranscriptItem {
	if index < 0 || index >= t.Len() {
		return nil
	}
	return t.entries.At(index)
}

// BlockIndex returns -1 if the transcript does not hold id.
func (t *Transcript) BlockIndex(id BlockID) int {
	first := t.FirstBlock()
	if id < first || id >= t.next {
		return -1
	}
	return int(id - first) //nolint:gosec // G115: bounded by the number of retained entries.
}

func (t *Transcript) BlockIDs() []BlockID {
	ids := make([]BlockID, 0, t.Len())
	for item := range t.entries.Values() {
		ids = append(ids, item.id)
	}
	return ids
}

// Replace gives content from Add or AddPending a new body. The item keeps its place, and a
// selection that touches it ends. A document changes only by itself. For an item that is
// gone Replace returns [ErrNotRetained].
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

// AddDocument appends a document and follows its changes.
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

// Close drops all items. What was published is still written. It panics while a frame is
// drawn or content is published, and any later change of the transcript panics too.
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
	// There may be no later frame to replace these.
	t.geometry = scene.Snapshot[TranscriptLayout]{}
	t.presentation = scene.Snapshot[transcriptPresentation]{}
	t.changed(t.next)
}

// RevealBlock scrolls to an item and reports whether the transcript holds it. The next
// frame finds the item in its own layout, so a resize or an edit before it does no harm.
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

// Last returns the body of the newest item. It is nil without items and for a document that
// is not prepared yet.
func (t *Transcript) Last() grid.Drawable {
	return t.ItemAt(t.Len() - 1).Body()
}

// Stage lays out all items at width for this frame. If the frame fails, the former layout
// stays. It panics like [scene.Snapshot.Stage], for a frame of another scene, and if the
// rows overflow an int.
func (t *Transcript) Stage(frame scene.Frame, width int) TranscriptLayout {
	requireProjection(t.element, frame)
	width = max(width, 0)
	key := transcriptLayoutKey{transcript: t.id, revision: t.revision, width: width}
	previous := t.geometry.Value()
	if previous.key == key {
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

// TranscriptView is what [Transcript.StageWindow] has prepared for drawing. Body is valid
// only while the frame is drawn.
type TranscriptView struct {
	Content TranscriptLayout
	Body    grid.View
	// BodyFrom is the row of Content at the top of Body. It is not the scroll offset, which
	// ignores the pinned header.
	BodyFrom   int
	Header     image.Rectangle
	HeaderFrom int
	Pinned     Pinned
}

// VisibleBlock returns the visible part of a block in coordinates of Body, or an empty
// rectangle.
func (v TranscriptView) VisibleBlock(id BlockID) image.Rectangle {
	top, height, ok := v.Content.Extent(id)
	if !ok {
		return image.Rectangle{}
	}
	return grid.Area(0, top-v.BodyFrom, v.Content.Width(), height).Intersect(v.Body.Visible())
}

// transcriptViewport splits the view into a pinned header and the body below it. The header
// covers rows and does not change the scroll range.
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

// offsetForBodyRow returns the greatest offset at which row is still in the body. The first
// row of the body grows with the offset, even while a header shrinks or is pushed out, so a
// binary search finds it.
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

// offsetKeeping keeps covered rows above row. If the header has another height after a
// reflow, row goes to the top of the body instead.
func (t *Transcript) offsetKeeping(content TranscriptLayout, row, covered, height int) int {
	offset := min(layout.Remaining(row, content.StartRow(), covered), layout.Remaining(content.Height(), height))
	if t.viewport(content, offset, height).bodyFrom() == row {
		return offset
	}
	return t.offsetForBodyRow(content, row, height)
}

// placeTarget scrolls as little as possible to show target below the pinned header. If its
// text is gone, the position stays.
func (t *Transcript) placeTarget(content TranscriptLayout, target any, from scrollGeometry) scrollGeometry {
	var first, last int
	switch target := target.(type) {
	case scrollRows:
		first, last = layout.Sum(content.StartRow(), target.first), layout.Sum(content.StartRow(), target.last)
	case BlockID:
		top, height, ok := content.Extent(max(target, t.FirstBlock()))
		if !ok {
			// The item is newer than this layout, so it goes behind everything in it.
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

// RestoreReading scrolls to the position that anchor had, in the block target of this
// transcript. A zero anchor means the start of target, and one that follows the end ignores
// target. It returns false if the transcript does not hold target. A scroll command before
// the next frame takes precedence.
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

// StageWindow prepares everything to draw the transcript in frame: the layout, the scroll
// position and the pinned header. It panics like [Transcript.Stage].
func (t *Transcript) StageWindow(frame scene.Frame) TranscriptView {
	width, height := frame.Size()
	old, now := t.geometry.Value(), t.scroll.standing()
	state := t.Stage(frame, width)
	scroll := t.scroll.stage(frame, state.Height(), height, func(target any, from scrollGeometry) scrollGeometry {
		return t.placeTarget(state, target, from)
	})
	// An edit above, another width and retired items all move rows. Keep the text at the
	// top in place.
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
