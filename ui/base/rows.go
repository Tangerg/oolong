package base

import (
	"cmp"
	"image"
	"slices"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// rows is what all controls with rows share: the items, which of them have a row, the
// cursor, and the keys, pointer and scrolling that address rows. The control around it
// prepares the changes and gives a row its meaning. K is the key of an item.
type rows[T any, K comparable] struct {
	rowsPolicy[T, K]
	dress
	changes subscriptions[struct{}]
	// holding delays the notification until inOneChange ends, and owed is set if there is one
	// to give then.
	holding, owed bool
	keys          *Bindings

	text                  func(T) string
	painter               RowPainter[T]
	maxRows               int
	wrap, followSelection bool
	feedback              requestFeedback

	// items is never reordered. order holds the index of each row's item, and nil means
	// that every item has a row at its index. Filtering, sorting and closing a branch
	// change only order, so there is nothing to put back. batch counts the replacements of
	// items.
	items  []T
	batch  uint64
	order  []int
	cursor int

	// revision changes whenever the cursor moves to another row, which ends a key sequence
	// begun on the old one. contentRevision changes whenever a row may show something else.
	revision        uint64
	contentRevision uint64

	scroll Scroll
	// presentation is what the last complete frame showed. Paging, pointer and keys all go
	// by it.
	presentation scene.Snapshot[rowsFrame[K]]
	pointer      Pointer
	pressed      rowPress[K]
}

// rowsPolicy is what a control adds to its rows. Every field may be nil.
type rowsPolicy[T any, K comparable] struct {
	// key returns false for an item without a key.
	key func(item T) (K, bool)
	// describe adds what only the control knows about the item at index at.
	describe func(at int, row Row[T]) Row[T]
	// paint is used if no painter is configured.
	paint RowPainter[T]
	// columns returns the width of an item for items that share lines. If it is nil, each
	// item has a line of its own.
	columns func(text string) int
	// handle runs an action on a row and reports whether the control has it.
	handle func(row int, action keymap.Action) bool
	// click is the action of a click on a row. If it is empty, a click only moves the
	// cursor.
	click keymap.Action
	// choose is set where the cursor follows an answer kept elsewhere. It asks for the
	// answer of a row.
	choose func(row int)
}

// itemName identifies an item wherever its row goes. One with a key keeps its name when the
// items are replaced, and any other has a name only until then.
type itemName[K comparable] struct {
	key   K
	keyed bool
	batch uint64
	index int
}

// rowPress is a press of the left button. A drag to another place clears acts, so that a
// press which moved the cursor does not also act.
type rowPress[K comparable] struct {
	item   itemName[K]
	action keymap.Action
	acts   bool
}

func (r *rows[T, K]) configure(config RowsConfig[T], policy rowsPolicy[T, K]) {
	requireNonNegative("MaxRows", config.MaxRows)
	r.rowsPolicy = policy
	r.text, r.painter, r.source = config.Text, config.Row, config.Look
	r.maxRows, r.wrap, r.followSelection = config.MaxRows, config.Wrap, config.FollowSelection
	if r.text == nil {
		r.text = func(T) string { return "" }
	}
}

func (r *rows[T, K]) attach(element scene.Element, keys bindingsConfig) {
	r.element, r.scroll.element = element, element
	r.scroll.place = func(target any, from scrollGeometry) scrollGeometry {
		return r.placeTarget(r.lay(r.presentation.Value().width), target, from)
	}
	keys.element, keys.subject = element, func() uint64 { return r.revision }
	r.keys = newBindings(keys)
}

func (r *rows[T, K]) present(config scene.ElementConfig, keys bindingsConfig) {
	semantics := config.Semantics
	config.Semantics = func() scene.Semantic {
		semantic := withFeedback(semantics(), r.Error())
		semantic.Content = r.contentVersion()
		return semantic
	}
	config.Measure, config.Paint = layout.MeasureRows(r.HeightForWidth), r.Draw
	config.Handle, config.Focusable, config.FocusChanged = r.handleEvent, always, r.focusChanged
	r.attach(scene.NewElement(config), keys)
}

func (r *rows[T, K]) Element() scene.Element { return r.element }

// Bindings uses the default keys of the control until a map is set.
func (r *rows[T, K]) Bindings() *Bindings { return r.keys }

// Items returns a copy of all items in the given order, with or without a row.
func (r *rows[T, K]) Items() []T { return slices.Clone(r.items) }

// Len counts all items, with or without a row.
func (r *rows[T, K]) Len() int { return len(r.items) }

// Shown returns the number of rows.
func (r *rows[T, K]) Shown() int {
	if r.order == nil {
		return len(r.items)
	}
	return len(r.order)
}

func (r *rows[T, K]) At(row int) (T, bool) {
	if row < 0 || row >= r.Shown() {
		var zero T
		return zero, false
	}
	return r.items[r.place(row)], true
}

// RowAt returns the row as a [RowPainter] gets it.
func (r *rows[T, K]) RowAt(row int) (Row[T], bool) {
	if row < 0 || row >= r.Shown() {
		return Row[T]{}, false
	}
	return readProjection(r.element, func() Row[T] { return r.row(row) }), true
}

// row runs callbacks of the application, so the caller must hold the element read-only.
func (r *rows[T, K]) row(at int) Row[T] {
	place := r.place(at)
	item := r.items[place]
	row := Row[T]{Item: item, Text: r.text(item), At: at, Selected: at == r.cursor}
	if r.describe == nil {
		return row
	}
	return r.describe(place, row)
}

// place returns the index of a row's item in items.
func (r *rows[T, K]) place(row int) int {
	if r.order == nil {
		return row
	}
	return r.order[row]
}

// adopt takes over items, which end the names of those without a key.
func (r *rows[T, K]) adopt(items []T) {
	r.items = items
	r.batch++
}

// name runs a callback of the application, so the caller must hold the element read-only.
func (r *rows[T, K]) name(row int) itemName[K] {
	index := r.place(row)
	if r.key != nil {
		if key, ok := r.key(r.items[index]); ok {
			return itemName[K]{key: key, keyed: true}
		}
	}
	return itemName[K]{batch: r.batch, index: index}
}

// rowOf returns the row that an item has now, or -1. It looks at near first.
func (r *rows[T, K]) rowOf(item itemName[K], near int) int {
	return readProjection(r.element, func() int {
		if near < r.Shown() && r.name(near) == item {
			return near
		}
		for row := range r.Shown() {
			if r.name(row) == item {
				return row
			}
		}
		return -1
	})
}

// current returns the item under the cursor, or zero if there are no rows.
func (r *rows[T, K]) current() itemName[K] {
	if r.Shown() == 0 {
		return itemName[K]{}
	}
	return readProjection(r.element, func() itemName[K] { return r.name(r.cursor) })
}

// Selected returns the row under the cursor, or -1 if there are no rows.
func (r *rows[T, K]) Selected() int {
	if r.Shown() == 0 {
		return -1
	}
	return r.cursor
}

// Current returns the item under the cursor.
func (r *rows[T, K]) Current() (T, bool) { return r.At(r.Selected()) }

// PresentedCurrent returns the item under the cursor if the last frame written to the
// terminal showed it there. Use it for a key command about an item that the user sees.
func (r *rows[T, K]) PresentedCurrent() (T, bool) {
	if shown, ok := r.presentation.Presented(r.element); ok && shown.current == r.current() {
		return r.Current()
	}
	var zero T
	return zero, false
}

// Select moves the cursor to a row, clamped to the rows there are. In a [Select] it asks
// for the answer of that row, and the cursor follows the answer.
func (r *rows[T, K]) Select(row int) {
	requireMutable(r.element)
	next := r.clampRow(row)
	if r.choose != nil {
		r.choose(next)
		return
	}
	if r.moveTo(next) {
		r.notifyChange()
	}
}

// moveTo reports whether the cursor has moved. It notifies nobody.
func (r *rows[T, K]) moveTo(row int) bool {
	if row == r.cursor {
		return false
	}
	r.cursor = row
	r.revision++
	r.scroll.show(cursorTarget{})
	return true
}

// Move moves the cursor by n rows, and past the ends only if Wrap is set.
func (r *rows[T, K]) Move(n int) {
	r.Select(moveIndex(r.cursor, n, r.Shown(), r.wrap))
}

func (r *rows[T, K]) clampRow(row int) int { return min(max(row, 0), max(r.Shown()-1, 0)) }

// publish applies a prepared change, which returns the new order and the cursor's row in
// it. Code of the application runs only after everything it can read is in place. A waiting
// key sequence goes on if the cursor is still on the same item. publish returns false if a
// subscriber has already made another change.
func (r *rows[T, K]) publish(change func() (order []int, cursor int)) bool {
	current, row := r.current(), r.cursor
	r.order, r.cursor = change()
	r.cursor = r.clampRow(r.cursor)
	r.contentRevision++
	published := r.contentRevision
	if r.Shown() == 0 {
		r.scroll.toTop()
	} else if r.cursor != row {
		r.scroll.show(cursorTarget{})
	}
	if r.current() == current {
		r.notifyChange()
	} else {
		r.keys.reset(r.notifyChange)
	}
	return r.contentRevision == published
}

// Hit returns the row of the item that the last complete frame showed at a point of the
// control. It returns false beside the rows, before the first frame and for an item that has
// no row any more.
func (r *rows[T, K]) Hit(point image.Point) (int, bool) {
	spot := r.spotAt(r.presentation.Value(), point)
	return spot.row, spot.hit
}

func (r *rows[T, K]) handleEvent(event scene.Event) scene.EventResult {
	if mouse, ok := event.Input().(input.Mouse); ok {
		return event.Result(r.mouse(event, mouse))
	}
	return r.keys.Answer(event)
}

// Do runs an action and reports whether it was handled.
func (r *rows[T, K]) Do(action keymap.Action) bool {
	requireMutable(r.element)
	return r.navigate(action) || r.handles(r.Selected(), action)
}

func (r *rows[T, K]) handles(row int, action keymap.Action) bool {
	return r.handle != nil && r.handle(row, action)
}

// Error returns the error of the last request made by key or click, or of the last search
// of a [Picker]. It is shown below the rows until the next one.
func (r *rows[T, K]) Error() error { return r.feedback.err }

func (r *rows[T, K]) navigate(action keymap.Action) bool {
	before := r.cursor
	page := max(r.presentation.Value().window-1, 1)
	switch action {
	case SelectPrev:
		r.Move(-1)
	case SelectNext:
		r.Move(1)
	case SelectPageUp:
		r.Move(-page)
	case SelectPageDown:
		r.Move(page)
	case SelectFirst:
		r.Select(0)
	case SelectLast:
		r.Select(r.Shown() - 1)
	default:
		return false
	}
	if r.cursor == before && r.Shown() != 0 {
		// Moving against an end still scrolls to the cursor.
		r.scroll.publish(r.scroll.show(cursorTarget{}))
	}
	return true
}

func (r *rows[T, K]) mouse(event scene.Event, report input.Mouse) bool {
	if r.presentation.Value().tracked {
		defer r.element.Invalidate()
	}
	switch report.Action {
	case input.WheelUp, input.WheelDown:
		return r.wheel(report)
	case input.MouseDown:
		return r.press(event, report)
	case input.MouseDrag:
		return r.drag(event, report)
	case input.MouseUp:
		return r.release(event, report)
	default:
		tracked, _ := event.Read(&r.presentation, func(shown rowsFrame[K]) bool { return shown.tracked })
		return r.pointer.handle(event, report) && tracked
	}
}

// under returns the spot that the pointer was aimed at, if that is known.
func (r *rows[T, K]) under(event scene.Event, report input.Mouse) (rowSpot[K], bool) {
	return event.Read(&r.presentation, func(shown rowsFrame[K]) rowSpot[K] { return r.spotAt(shown, report.Pos) })
}

// spotAt returns the item that a frame showed at a point, with the row it has now.
func (r *rows[T, K]) spotAt(shown rowsFrame[K], point image.Point) rowSpot[K] {
	at := shown.at(point)
	if at < 0 {
		return rowSpot[K]{}
	}
	item := shown.items[at-shown.from]
	row := r.rowOf(item, at)
	if row < 0 {
		return rowSpot[K]{}
	}
	return rowSpot[K]{hit: true, item: item, row: row, action: shown.actionAt(point)}
}

func (r *rows[T, K]) wheel(report input.Mouse) bool {
	r.pointer.Left()
	if r.followSelection {
		r.Move(r.scroll.wheel.Accumulate(report))
		return true
	}
	return r.scroll.HandleWheel(report)
}

func (r *rows[T, K]) press(event scene.Event, report input.Mouse) bool {
	r.pointer.Left()
	spot, _ := r.under(event, report)
	if report.Button != input.ButtonLeft || !spot.hit || !r.pointer.handle(event, report) {
		return false
	}
	r.pressed = rowPress[K]{item: spot.item, action: spot.action, acts: true}
	r.Select(spot.row)
	return true
}

// drag goes on after a refresh, but not after a replacement of items without a key, which
// leaves nothing of what was pressed.
func (r *rows[T, K]) drag(event scene.Event, report input.Mouse) bool {
	if !r.pointer.handle(event, report) || !r.pressed.item.keyed && r.pressed.item.batch != r.batch {
		return false
	}
	spot, known := r.under(event, report)
	if !known || r.pressed.on(spot) {
		return true
	}
	r.pressed.acts = false
	if spot.hit {
		r.Select(spot.row)
	}
	return spot.hit
}

func (r *rows[T, K]) release(event scene.Event, report input.Mouse) bool {
	if !r.pointer.handle(event, report) {
		return false
	}
	if r.pointer.Clicked(input.ButtonLeft) {
		spot, _ := r.under(event, report)
		if action := cmp.Or(spot.action, r.click); r.pressed.on(spot) && action != "" {
			r.handles(spot.row, action)
		}
	}
	return true
}

// on reports whether the pointer has never left what was pressed.
func (p rowPress[K]) on(spot rowSpot[K]) bool {
	return p.acts && spot.item == p.item && spot.action == p.action
}

func (r *rows[T, K]) focusChanged(has bool) {
	if !has {
		r.pointer.Left()
		r.keys.reset(nil)
	}
}

func (r *rows[T, K]) Scroll() *Scroll { return &r.scroll }

// HeightForWidth is limited by MaxRows in [RowsConfig], plus a row for an error.
func (r *rows[T, K]) HeightForWidth(width int) int {
	lines := r.lay(width).lines
	if r.maxRows > 0 {
		lines = min(lines, r.maxRows)
	}
	return layout.Sum(lines, feedbackRows(r.Error()))
}

func (r *rows[T, K]) Draw(frame scene.Frame) { r.DrawRows(frame, r.painter) }

// DrawRows draws the rows with a painter made for this frame, for example one that aligns
// columns across all rows. Nil uses the control's own painter. It panics unless the control
// is mounted in the scene of frame.
func (r *rows[T, K]) DrawRows(frame scene.Frame, paint RowPainter[T]) {
	requireProjection(r.element, frame)
	r.draw(feedbackFrame(frame, r.Error(), r.Look()), paint)
}

func (r *rows[T, K]) draw(frame scene.Frame, paint RowPainter[T]) {
	if paint == nil {
		paint = r.paint
	}
	width, height := frame.Size()
	laid := r.lay(width)
	scroll := r.scroll.stage(frame, laid.lines, height, func(target any, from scrollGeometry) scrollGeometry {
		return r.placeTarget(laid, target, from)
	})
	selected := r.Selected()
	if r.followSelection && selected >= 0 {
		line := laid.area(selected).Min.Y
		scroll.Reveal(line, line)
	}
	r.pointer.Stage(frame, frame.Bounds())
	shown := rowsFrame[K]{rowLayout: laid, visible: frame.Visible(), window: height, first: scroll.Offset()}
	shown.from = laid.firstFrom(shown.first + shown.visible.Min.Y)
	shown.items = make([]itemName[K], 0, min(shown.visible.Dy(), laid.lines))
	look, at := r.Look(), shown.from
	var pointer rowPointer
	var item itemName[K]
	var row Row[T]
	read := func() { item, row = r.name(at), r.row(at) }
	for ; at < r.Shown() && shown.area(at).Min.Y < shown.visible.Max.Y; at++ {
		area := shown.area(at)
		r.element.ReadOnly(read)
		shown.items = append(shown.items, item)
		if at == selected && area.Overlaps(shown.visible) {
			shown.current = item
		}
		r.point(&pointer, item, area)
		paint(RowView{View: frame.Sub(area).View, Look: look, pointer: &pointer}, row)
	}
	shown.targets, shown.tracked = pointer.targets, pointer.asked
	r.presentation.Stage(frame, shown)
}

// point uses the layout of the frame being drawn, so that a row which scrolls under a
// resting pointer shows what a press would reach.
func (r *rows[T, K]) point(pointer *rowPointer, item itemName[K], area image.Rectangle) {
	at, _ := r.pointer.Position()
	pointer.origin, pointer.at = area.Min, at.Sub(area.Min)
	pointer.over, pointer.claimed = r.pointer.Over() && at.In(area), false
	pointer.pressed = r.pointer.Pressing() && r.pressed.acts && r.pressed.item == item
	pointer.action = r.pressed.action
}

// placeTarget gets the committed layout between frames and the new one while drawing.
func (r *rows[T, K]) placeTarget(laid rowLayout, target any, from scrollGeometry) scrollGeometry {
	if target != (cursorTarget{}) {
		return placeRows(target, from)
	}
	from.layout(laid.lines, from.window)
	if selected := r.Selected(); selected >= 0 {
		line := laid.area(selected).Min.Y
		from.revealRange(line, line)
	}
	return from
}

// rowGap is the space between items that share a line.
const rowGap = 2

func (r *rows[T, K]) lay(width int) rowLayout {
	width = max(width, 0)
	laid := rowLayout{width: width, lines: r.Shown()}
	if r.columns == nil || laid.lines == 0 {
		return laid
	}
	laid.areas = make([]image.Rectangle, r.Shown())
	at := image.Point{}
	for row := range laid.areas {
		columns := min(r.columns(r.text(r.items[r.place(row)])), width)
		if layout.Sum(at.X, columns) > width {
			at = image.Pt(0, at.Y+1)
		}
		laid.areas[row] = grid.Area(at.X, at.Y, columns, 1)
		at.X = layout.Sum(at.X, columns, rowGap)
	}
	laid.lines = at.Y + 1
	return laid
}

type rowLayout struct {
	width, lines int
	// areas holds the place of each row when rows share lines. Nil means one line per row.
	areas []image.Rectangle
}

func (r rowLayout) area(row int) image.Rectangle {
	if r.areas == nil {
		return grid.Area(0, row, r.width, 1)
	}
	return r.areas[row]
}

// firstFrom returns the first row on line or below it.
func (r rowLayout) firstFrom(line int) int {
	if r.areas == nil {
		return line
	}
	row, _ := slices.BinarySearchFunc(r.areas, line, func(area image.Rectangle, line int) int {
		return cmp.Compare(area.Min.Y, line)
	})
	return row
}

// rowAt returns -1 if there is no row at point.
func (r rowLayout) rowAt(point image.Point) int {
	if r.areas != nil {
		return slices.IndexFunc(r.areas, point.In)
	}
	if point.Y < 0 || point.Y >= r.lines {
		return -1
	}
	return point.Y
}

// rowSpot is the item at a point and, if the point is on a target, the action of the
// target. Without a hit it is zero.
type rowSpot[K comparable] struct {
	hit    bool
	item   itemName[K]
	row    int
	action keymap.Action
}

// rowsFrame is what one frame showed. first is the line at the top.
type rowsFrame[K comparable] struct {
	rowLayout
	visible       image.Rectangle
	window, first int
	// items holds what was on the visible rows, which begin with row from.
	items []itemName[K]
	from  int
	// current is the item under the cursor, or zero if it was not visible.
	current itemName[K]
	targets []rowTarget
	// tracked is set if a painter asked about the pointer, so that the frame depends on it.
	tracked bool
}

func (f rowsFrame[K]) area(row int) image.Rectangle {
	return f.rowLayout.area(row).Sub(image.Pt(0, f.first))
}

// at returns the row that the frame had at a point, or -1.
func (f rowsFrame[K]) at(point image.Point) int {
	if !point.In(f.visible) {
		return -1
	}
	return f.rowAt(point.Add(image.Pt(0, f.first)))
}

func (f rowsFrame[K]) actionAt(point image.Point) keymap.Action {
	for _, target := range f.targets {
		if point.In(target.area) {
			return target.action
		}
	}
	return ""
}

// Subscribe calls callback on the UI goroutine after every change of the rows or the
// cursor. The result ends the subscription. A nil callback panics.
func (r *rows[T, K]) Subscribe(callback func()) func() {
	if callback == nil {
		panic("base: nil rows subscriber")
	}
	return r.changes.add(func(struct{}) { callback() })
}

func (r *rows[T, K]) notifyChange() {
	if r.holding {
		r.owed = true
		return
	}
	r.changes.publish(struct{}{}, r.element.Invalidate)
}

// inOneChange notifies once, after all that change does to the rows, even if it panics.
func (r *rows[T, K]) inOneChange(change func()) {
	if r.holding {
		change()
		return
	}
	r.holding = true
	defer func() {
		owed := r.owed
		r.holding, r.owed = false, false
		if owed {
			r.notifyChange()
		}
	}()
	change()
}

// Row returns the configured painter, or nil for the default.
func (r *rows[T, K]) Row() RowPainter[T] { return r.painter }

func (r *rows[T, K]) SetRow(value RowPainter[T]) {
	setting.Replace(r.element, &r.painter, value)
}

func (r *rows[T, K]) MaxRows() int { return r.maxRows }

// SetMaxRows limits the height the control asks for. Zero means no limit, and a negative
// limit panics.
func (r *rows[T, K]) SetMaxRows(value int) {
	requireNonNegative("MaxRows", value)
	setting.Assign(r.element, &r.maxRows, value)
}

func (r *rows[T, K]) Wrap() bool { return r.wrap }

func (r *rows[T, K]) SetWrap(value bool) {
	setting.Assign(r.element, &r.wrap, value)
}

func (r *rows[T, K]) contentVersion() scene.ContentVersion {
	return scene.ContentVersion{Revision: r.contentRevision}
}
