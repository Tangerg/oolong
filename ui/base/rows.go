package base

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"slices"
	"strconv"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// RowsConfig is what a [List] and a [Tree] have in common: the items, what names and
// reads one, how its row looks and what acting on it does.
type RowsConfig[T any] struct {
	// Items are copied. An item's own data stays the caller's.
	Items []T
	// Key names an item, so the cursor and a tree's open branches follow it when the
	// items are replaced. An item without a key is known by its place. Two items that
	// share a key panic. Key must be observationally pure.
	Key func(item T) string
	// Text is what an item reads as: the default row, what a pattern is matched
	// against, and what automation is told. Nil reads every item as empty. It runs
	// while a frame is prepared and must be observationally pure.
	Text func(item T) string
	// Row draws one row. Nil draws what the item reads as.
	Row RowPainter[T]
	// Act runs an action on an item: [Activate] for a click or the key bound to it, and
	// every other action the key map binds that the control has no use for itself. A
	// key acts only on an item the reader could see under the cursor.
	//
	// Act reports what took effect, whatever its error. [scene.ErrUnavailable] without
	// an effect declines the action, which leaves its key to the containing control. Any
	// other error is shown below the rows until the next action.
	Act func(ctx context.Context, item T, action keymap.Action) (scene.ActionState, error)
	// Actions are what automation can ask of Act besides [Activate].
	Actions []RowAction
	// Keys of nil uses the control's defaults.
	Keys *keymap.Map
	// Wrap moves the cursor across the ends instead of stopping there.
	Wrap bool
	// FollowSelection keeps the cursor visible through a resize and moves it with the
	// wheel instead of scrolling independently.
	FollowSelection bool
}

// RowAction offers automation an action of [RowsConfig.Act] on a row it names.
type RowAction struct {
	ID     scene.ActionID
	Label  string
	Action keymap.Action
}

// rows is the collection inside every control that shows one: the items as the caller
// gave them, which of them have a row, the row the cursor is on, and the keys, pointer
// and scrolling that address rows. The control around it adds its policy and prepares
// replacements; rows publishes them.
type rows[T any] struct {
	rowsPolicy[T]
	changes subscriptions[struct{}]
	element scene.Element
	keys    *Bindings

	key, text             func(T) string
	painter               RowPainter[T]
	act                   func(context.Context, T, keymap.Action) (scene.ActionState, error)
	wrap, followSelection bool
	feedback              requestFeedback

	// items is the source and is never reordered. order holds the place in it of each
	// row's item; nil gives every item its own place. Narrowing, sorting and closing a
	// branch replace order alone, so nothing has to be put back to undo them.
	items  []T
	order  []int
	cursor int

	// version identifies the item under the cursor. Keys act on that item, so moving
	// the cursor revokes a sequence still waiting without changing row addresses.
	version         *byte
	contentRevision uint64

	scroll Scroll
	// presentation is the committed window and what it holds. A page, a press and a
	// key must refer to the same complete frame.
	presentation scene.Snapshot[rowsFrame]
	pointer      Pointer
	// pressed is where a captured left press began. Dragging it elsewhere clears it, so
	// a press that moved the cursor cannot also act.
	pressed rowSpot
}

// rowsPolicy is what one control adds to its rows. A nil entry adds nothing.
type rowsPolicy[T any] struct {
	// describe completes the row of the item at a place in the source.
	describe func(at int, row Row[T]) Row[T]
	// paint draws a row that has no other painter.
	paint RowPainter[T]
	// own runs an action of the control's own on a row and reports whether it was one.
	own func(row int, action keymap.Action) bool
	// click is the action a click on a row runs. Empty leaves a click to the cursor.
	click keymap.Action
	// moved hears that the cursor is on another row before any subscriber does.
	moved func()
}

func (l *rows[T]) configure(config RowsConfig[T], policy rowsPolicy[T]) {
	l.rowsPolicy = policy
	l.key, l.text, l.painter, l.act = config.Key, config.Text, config.Row, config.Act
	l.wrap, l.followSelection = config.Wrap, config.FollowSelection
	if l.text == nil {
		l.text = func(T) string { return "" }
	}
}

// attach connects the rows to the element that presents them and to the keys that
// run do on the item under the cursor.
func (l *rows[T]) attach(element scene.Element, keys *keymap.Map, defaults func() *keymap.Map, do func(keymap.Action) bool) {
	l.element, l.scroll.element, l.scroll.place = element, element, l.placeTarget
	l.keys = newBindings(bindingsConfig{
		element: element, keys: keys, defaults: defaults, do: do,
		subject: func() *byte { return l.version },
	})
}

// present builds the element of a control that is nothing but its rows. The control
// supplies its own semantics and actions.
func (l *rows[T]) present(config RowsConfig[T], defaults func() *keymap.Map, semantics func() scene.Semantic, actions ...scene.ActionBinding) {
	l.attach(scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(l.HeightForWidth), Paint: l.Draw,
		Handle: l.handleEvent, Focusable: always, FocusChanged: l.focusChanged,
		Content: l.contentVersion,
		Semantics: func() scene.Semantic {
			semantic := semantics()
			semantic.Value = strconv.Itoa(l.Selected())
			return withFeedback(semantic, l.Error())
		},
		Actions: append(l.actions(config), actions...),
	}), config.Keys, defaults, l.keyAction)
}

func (l *rows[T]) Element() scene.Element { return l.element }

// Bindings reads the control's default keys until a map is set.
func (l *rows[T]) Bindings() *Bindings { return l.keys }

// Items returns a copy of the items in the caller's order, shown or not.
func (l *rows[T]) Items() []T { return slices.Clone(l.items) }

// Len is how many items there are, shown or not.
func (l *rows[T]) Len() int { return len(l.items) }

// Shown is how many items have a row.
func (l *rows[T]) Shown() int {
	if l.order == nil {
		return len(l.items)
	}
	return len(l.order)
}

// At is the item on a row, and whether there is such a row.
func (l *rows[T]) At(row int) (T, bool) {
	if row < 0 || row >= l.Shown() {
		var zero T
		return zero, false
	}
	return l.items[l.source(row)], true
}

// RowAt is a row as its painter sees it, and whether there is one. Reading it calls
// [RowsConfig.Text].
func (l *rows[T]) RowAt(row int) (Row[T], bool) {
	if row < 0 || row >= l.Shown() {
		return Row[T]{}, false
	}
	return readProjection(l.element, func() Row[T] { return l.row(row) }), true
}

// row reads an existing row. Callers hold the element read-only, because reading an
// item can run its owner's callbacks.
func (l *rows[T]) row(at int) Row[T] {
	source := l.source(at)
	item := l.items[source]
	row := Row[T]{Item: item, Text: l.text(item), At: at, Selected: at == l.cursor}
	if l.describe == nil {
		return row
	}
	return l.describe(source, row)
}

// source is the place among the items of the one an existing row shows.
func (l *rows[T]) source(row int) int {
	if l.order == nil {
		return row
	}
	return l.order[row]
}

// Selected is the row under the cursor, or -1 when no item has a row.
func (l *rows[T]) Selected() int {
	if l.Shown() == 0 {
		return -1
	}
	return l.cursor
}

// Current is the item under the cursor, and whether there is one.
func (l *rows[T]) Current() (T, bool) { return l.At(l.Selected()) }

// PresentedCurrent returns the item under the cursor only if the last written frame
// showed it there. Use it for keyboard commands about a visible item. Current remains
// independent of presentation.
func (l *rows[T]) PresentedCurrent() (T, bool) {
	p, ok := l.presentation.Presented(l.element)
	if ok && p.contentRevision == l.contentRevision && p.selected == l.Selected() && !p.visible.Empty() {
		if y := p.selected - p.first; y >= p.visible.Min.Y && y < p.visible.Max.Y {
			return l.At(p.selected)
		}
	}
	var zero T
	return zero, false
}

// Select moves the cursor to a row, clamped to those there are.
func (l *rows[T]) Select(row int) {
	requireMutable(l.element)
	next := l.clampRow(row)
	if next == l.cursor {
		return
	}
	l.cursor, l.version = next, new(byte)
	l.scroll.show(cursorTarget{})
	if l.moved != nil {
		l.moved()
	}
	l.notifyChange()
}

// Move shifts the cursor by n rows, crossing the ends only if asked to.
func (l *rows[T]) Move(n int) {
	l.Select(moveIndex(l.cursor, n, l.Shown(), l.wrap))
}

func (l *rows[T]) clampRow(row int) int { return min(max(row, 0), max(l.Shown()-1, 0)) }

// successors finds the items of today in their replacement: it maps a place among the
// items to the place of the same item there, or to -1. An item without a key is
// whichever keyless one has its place. Two items sharing a key would leave a later
// lookup to chance, so they are refused before anything changes.
func (l *rows[T]) successors(items []T) func(at int) int {
	if l.key == nil {
		return func(at int) int {
			if at < len(items) {
				return at
			}
			return -1
		}
	}
	places := make(map[string]int, len(items))
	for at, item := range items {
		key := l.key(item)
		if _, taken := places[key]; taken && key != "" {
			panic(fmt.Sprintf("base: two items have the key %q", key))
		}
		places[key] = at
	}
	return func(at int) int {
		if key := l.key(l.items[at]); key != "" {
			if next, ok := places[key]; ok {
				return next
			}
			return -1
		}
		if at < len(items) && l.key(items[at]) == "" {
			return at
		}
		return -1
	}
}

// publish makes one prepared change of the items or their rows: change applies it and
// returns the new order and the cursor's row in it. No application code runs before
// everything a subscriber can read is in place, and a sequence of keys still waiting
// is abandoned with the rows it was typed at. It reports whether the change still
// stands, which a subscriber can end by making another.
func (l *rows[T]) publish(change func() (order []int, cursor int)) bool {
	return l.keys.reset(func() {
		before := l.cursor
		l.order, l.cursor = change()
		l.cursor = l.clampRow(l.cursor)
		l.contentRevision++
		l.version = new(byte)
		l.pointer.Left()
		if l.Shown() == 0 {
			l.scroll.toTop()
		} else if l.cursor != before {
			l.scroll.show(cursorTarget{})
		}
		l.notifyChange()
	})
}

// Hit returns the row at a point in the control's local coordinates, using the visible
// area and scroll position of its last complete frame. Clipped points and blank rows
// miss. Before the first draw, or after the rows change until another frame commits,
// no point hits. Hit changes neither selection nor scrolling.
func (l *rows[T]) Hit(point image.Point) (int, bool) {
	spot, hit := l.presentation.Value().spot(point, l.contentRevision)
	return spot.row, hit
}

func (l *rows[T]) handleEvent(event scene.Event) scene.EventResult {
	if mouse, ok := event.Input().(input.Mouse); ok {
		return event.Result(l.mouse(event, mouse))
	}
	return l.keys.answer(event)
}

// Do runs an action by name and reports whether anything took it: movement and the
// control's other actions, then [RowsConfig.Act] on the item under the cursor.
func (l *rows[T]) Do(action keymap.Action) bool {
	requireMutable(l.element)
	return l.navigate(action) || l.actOn(l.Selected(), action)
}

// keyAction is Do for a key. Once the control has been on screen, a key reaches Act
// only for an item the reader could see under the cursor, and is otherwise used up:
// they pressed it at something that is no longer there.
func (l *rows[T]) keyAction(action keymap.Action) bool {
	if l.navigate(action) || l.owns(l.Selected(), action) {
		return true
	}
	if l.act == nil {
		return false
	}
	if l.element.HasBeenAttached() {
		if _, seen := l.PresentedCurrent(); !seen {
			return true
		}
	}
	return l.perform(l.Selected(), action)
}

// actOn runs an action on a row, for whichever of the control and Act takes it.
func (l *rows[T]) actOn(row int, action keymap.Action) bool {
	return l.owns(row, action) || l.act != nil && l.perform(row, action)
}

func (l *rows[T]) owns(row int, action keymap.Action) bool {
	return l.own != nil && l.own(row, action)
}

// perform runs Act for a reader, who is shown what went wrong.
func (l *rows[T]) perform(row int, action keymap.Action) bool {
	return l.feedback.run(l.element, func() (scene.ActionState, error) {
		return l.request(context.Background(), row, action)
	})
}

// Request runs [RowsConfig.Act] on a row and returns its outcome to the caller, without
// moving the cursor or showing an error below the rows. It returns
// [scene.ErrUnavailable] for a row that is not there. For a row observed earlier, use
// the element's semantic actions, which refuse it once the rows have changed.
func (l *rows[T]) Request(ctx context.Context, row int, action keymap.Action) (scene.ActionState, error) {
	requireMutable(l.element)
	state, err := l.request(ctx, row, action)
	if state != scene.Unchanged {
		l.element.Invalidate()
	}
	return state, err
}

func (l *rows[T]) request(ctx context.Context, row int, action keymap.Action) (scene.ActionState, error) {
	if err := context.Cause(ctx); err != nil {
		return scene.Unchanged, err
	}
	item, ok := l.At(row)
	if !ok || l.act == nil {
		return scene.Unchanged, scene.ErrUnavailable
	}
	state, err := l.act(ctx, item, action)
	if invalid := state.Validate(); invalid != nil {
		return scene.Unchanged, errors.Join(err, invalid)
	}
	return state, err
}

// Error is what went wrong with the last action a key or a click ran on an item. Request
// and semantic actions return their errors to the caller instead.
func (l *rows[T]) Error() error { return l.feedback.err }

func (l *rows[T]) navigate(action keymap.Action) bool {
	before := l.cursor
	page := max(l.presentation.Value().window-1, 1)
	switch action {
	case SelectPrev:
		l.Move(-1)
	case SelectNext:
		l.Move(1)
	case SelectPageUp:
		l.Move(-page)
	case SelectPageDown:
		l.Move(page)
	case SelectFirst:
		l.Select(0)
	case SelectLast:
		l.Select(l.Shown() - 1)
	default:
		return false
	}
	if l.cursor == before && l.Shown() != 0 {
		// Explicit navigation requests visibility even at a boundary.
		l.scroll.publish(l.scroll.show(cursorTarget{}))
	}
	return true
}

// mouse settles report, the event's in the coordinates of the staged rows, against the
// rows the reader pointed at.
func (l *rows[T]) mouse(event scene.Event, report input.Mouse) bool {
	if l.presentation.Value().tracked {
		defer l.element.Invalidate()
	}
	shown, _ := event.Read(&l.presentation)
	switch report.Action {
	case input.WheelUp, input.WheelDown:
		return l.wheel(report, shown)
	case input.MouseDown:
		return l.press(event, report, shown)
	case input.MouseDrag:
		return l.drag(event, report, shown)
	case input.MouseUp:
		return l.release(event, report, shown)
	default:
		return l.pointer.handle(event, report) && shown.tracked
	}
}

func (l *rows[T]) wheel(report input.Mouse, shown rowsFrame) bool {
	if !report.Pos.In(shown.visible) {
		return false
	}
	l.pointer.Left()
	if l.followSelection {
		l.Move(l.scroll.wheel.Accumulate(report))
		return true
	}
	return l.scroll.HandleWheel(report)
}

// press moves the cursor to the row a left press landed on.
func (l *rows[T]) press(event scene.Event, report input.Mouse, shown rowsFrame) bool {
	l.pointer.Left()
	spot, hit := shown.spot(report.Pos, l.contentRevision)
	if report.Button != input.ButtonLeft || !hit || !l.pointer.handle(event, report) {
		return false
	}
	l.pressed = spot
	l.Select(spot.row)
	return true
}

// drag moves the cursor with a press still held. Reaching another row or target takes
// back the action that press began.
func (l *rows[T]) drag(event scene.Event, report input.Mouse, shown rowsFrame) bool {
	if !l.pointer.handle(event, report) {
		return false
	}
	spot, hit := shown.spot(report.Pos, l.contentRevision)
	if !hit || spot != l.pressed {
		l.pressed.row = -1
	}
	if hit {
		l.Select(spot.row)
	}
	return hit
}

// release settles a left press, acting on the row it began and ended on.
func (l *rows[T]) release(event scene.Event, report input.Mouse, shown rowsFrame) bool {
	if !l.pointer.handle(event, report) {
		return false
	}
	if l.pointer.Clicked(input.ButtonLeft) {
		spot, hit := shown.spot(report.Pos, l.contentRevision)
		if action := cmp.Or(spot.action, l.click); hit && spot == l.pressed && action != "" {
			l.actOn(spot.row, action)
		}
	}
	return true
}

// Losing focus cancels an unfinished gesture or key sequence.
func (l *rows[T]) focusChanged(has bool) {
	if !has {
		l.pointer.Left()
		l.keys.reset(nil)
	}
}

func (l *rows[T]) Scroll() *Scroll { return &l.scroll }

// HeightForWidth is every row, and one more for an error below them.
func (l *rows[T]) HeightForWidth(int) int { return layout.Sum(l.Shown(), feedbackRows(l.Error())) }

func (l *rows[T]) Draw(frame scene.Frame) { l.DrawWith(frame, Look{}) }

// DrawWith paints the rows using this frame's look without changing configuration.
// It panics unless the control is mounted in the frame's scene outside read-only
// projection.
func (l *rows[T]) DrawWith(frame scene.Frame, look Look) { l.DrawRows(frame, look, l.painter) }

// DrawRows paints the rows with a painter of this frame's own, for an appearance that
// lays its rows out together. Nil draws them as the control does by default. Selection,
// scrolling and pointer routing stay with the control.
// It panics under the same conditions as DrawWith.
func (l *rows[T]) DrawRows(frame scene.Frame, look Look, paint RowPainter[T]) {
	requireProjection(l.element, frame)
	l.draw(feedbackFrame(frame, l.Error(), look), look, paint)
}

// draw paints and stages the visible rows in a frame its caller has admitted.
func (l *rows[T]) draw(frame scene.Frame, look Look, paint RowPainter[T]) {
	if paint == nil {
		paint = l.paint
	}
	width, height := frame.Size()
	selected := l.Selected()
	scroll := l.scroll.Stage(frame, l.Shown(), height)
	if l.followSelection && selected >= 0 {
		scroll.Reveal(selected, selected)
	}
	l.pointer.Stage(frame, frame.Bounds())
	shown := rowsFrame{
		contentRevision: l.contentRevision, visible: frame.Visible(), window: height,
		first: scroll.Offset(), total: l.Shown(), selected: selected,
	}
	var pointer rowPointer
	for y := shown.visible.Min.Y; y < min(shown.visible.Max.Y, shown.total-shown.first); y++ {
		at := shown.first + y
		l.point(&pointer, at, y)
		row := readProjection(l.element, func() Row[T] { return l.row(at) })
		paint(RowView{View: frame.Sub(grid.Area(0, y, width, 1)).View, Look: look, pointer: &pointer}, row)
	}
	shown.targets, shown.tracked = pointer.targets, pointer.asked
	l.presentation.Stage(frame, shown)
}

// point says how the pointer stands to one row of the frame being drawn. The frame's own
// layout decides, so a row that scrolls under a resting pointer shows what a press
// there would reach.
func (l *rows[T]) point(pointer *rowPointer, row, y int) {
	at, _ := l.pointer.Position()
	pointer.x, pointer.y = at.X, y
	pointer.over, pointer.claimed = l.pointer.Over() && at.Y == y, false
	pointer.pressed = l.pointer.Pressing() && l.pressed.row == row
	pointer.action = l.pressed.action
}

func (l *rows[T]) placeTarget(target any, from scrollGeometry) scrollGeometry {
	if target != (cursorTarget{}) {
		return placeRows(target, from)
	}
	from.layout(l.Shown(), from.window)
	from.revealRange(l.cursor, l.cursor)
	return from
}

// rowSpot is a row and the action of the target on it that a point reached, empty for
// the row itself.
type rowSpot struct {
	row    int
	action keymap.Action
}

// rowsFrame is what one frame showed.
type rowsFrame struct {
	contentRevision                uint64
	visible                        image.Rectangle
	window, first, total, selected int
	targets                        []rowTarget
	// tracked says that a painter asked about the pointer, so moving it changes the frame.
	tracked bool
}

// spot is what a point reached in this frame, unless the rows have changed since.
func (f rowsFrame) spot(point image.Point, revision uint64) (rowSpot, bool) {
	row := f.first + point.Y
	if f.contentRevision != revision || !point.In(f.visible) || row >= f.total {
		return rowSpot{}, false
	}
	spot := rowSpot{row: row}
	if i := slices.IndexFunc(f.targets, func(target rowTarget) bool { return point.In(target.area) }); i >= 0 {
		spot.action = f.targets[i].action
	}
	return spot, true
}

// Subscribe observes completed changes of the rows or the cursor on the UI owner
// sequence. The returned function removes the observer and may be called twice.
// It panics for a nil callback.
func (l *rows[T]) Subscribe(callback func()) func() {
	if callback == nil {
		panic("base: nil list subscriber")
	}
	return l.changes.add(func(struct{}) { callback() })
}

func (l *rows[T]) notifyChange() {
	l.changes.publish(struct{}{}, l.element.Invalidate)
}

// Row is the configured painter, or nil while the control draws its own rows.
func (l *rows[T]) Row() RowPainter[T] { return l.painter }

func (l *rows[T]) SetRow(value RowPainter[T]) {
	setting.Replace(l.element, &l.painter, value)
}

func (l *rows[T]) Wrap() bool { return l.wrap }

func (l *rows[T]) SetWrap(value bool) {
	setting.Assign(l.element, &l.wrap, value)
}

func (l *rows[T]) contentVersion() scene.ContentVersion {
	return scene.ContentVersion{Revision: l.contentRevision}
}
