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

func (l *rows[T, K]) configure(config RowsConfig[T], policy rowsPolicy[T, K]) {
	requireNonNegative("MaxRows", config.MaxRows)
	l.rowsPolicy = policy
	l.text, l.painter, l.source = config.Text, config.Row, config.Look
	l.maxRows, l.wrap, l.followSelection = config.MaxRows, config.Wrap, config.FollowSelection
	if l.text == nil {
		l.text = func(T) string { return "" }
	}
}

func (l *rows[T, K]) attach(element scene.Element, keys bindingsConfig) {
	l.element, l.scroll.element = element, element
	l.scroll.place = func(target any, from scrollGeometry) scrollGeometry {
		return l.placeTarget(l.lay(l.presentation.Value().width), target, from)
	}
	keys.element, keys.subject = element, func() uint64 { return l.revision }
	l.keys = newBindings(keys)
}

func (l *rows[T, K]) present(config scene.ElementConfig, keys bindingsConfig) {
	semantics := config.Semantics
	config.Semantics = func() scene.Semantic {
		semantic := withFeedback(semantics(), l.Error())
		semantic.Content = l.contentVersion()
		return semantic
	}
	config.Measure, config.Paint = layout.MeasureRows(l.HeightForWidth), l.Draw
	config.Handle, config.Focusable, config.FocusChanged = l.handleEvent, always, l.focusChanged
	l.attach(scene.NewElement(config), keys)
}

func (l *rows[T, K]) Element() scene.Element { return l.element }

// Bindings uses the default keys of the control until a map is set.
func (l *rows[T, K]) Bindings() *Bindings { return l.keys }

// Items returns a copy of all items in the given order, with or without a row.
func (l *rows[T, K]) Items() []T { return slices.Clone(l.items) }

// Len counts all items, with or without a row.
func (l *rows[T, K]) Len() int { return len(l.items) }

// Shown returns the number of rows.
func (l *rows[T, K]) Shown() int {
	if l.order == nil {
		return len(l.items)
	}
	return len(l.order)
}

func (l *rows[T, K]) At(row int) (T, bool) {
	if row < 0 || row >= l.Shown() {
		var zero T
		return zero, false
	}
	return l.items[l.place(row)], true
}

// RowAt returns the row as a [RowPainter] gets it.
func (l *rows[T, K]) RowAt(row int) (Row[T], bool) {
	if row < 0 || row >= l.Shown() {
		return Row[T]{}, false
	}
	return readProjection(l.element, func() Row[T] { return l.row(row) }), true
}

// row runs callbacks of the application, so the caller must hold the element read-only.
func (l *rows[T, K]) row(at int) Row[T] {
	place := l.place(at)
	item := l.items[place]
	row := Row[T]{Item: item, Text: l.text(item), At: at, Selected: at == l.cursor}
	if l.describe == nil {
		return row
	}
	return l.describe(place, row)
}

// place returns the index of a row's item in items.
func (l *rows[T, K]) place(row int) int {
	if l.order == nil {
		return row
	}
	return l.order[row]
}

// adopt takes over items, which end the names of those without a key.
func (l *rows[T, K]) adopt(items []T) {
	l.items = items
	l.batch++
}

// name runs a callback of the application, so the caller must hold the element read-only.
func (l *rows[T, K]) name(row int) itemName[K] {
	index := l.place(row)
	if l.key != nil {
		if key, ok := l.key(l.items[index]); ok {
			return itemName[K]{key: key, keyed: true}
		}
	}
	return itemName[K]{batch: l.batch, index: index}
}

// rowOf returns the row that an item has now, or -1. It looks at near first.
func (l *rows[T, K]) rowOf(item itemName[K], near int) int {
	return readProjection(l.element, func() int {
		if near < l.Shown() && l.name(near) == item {
			return near
		}
		for row := range l.Shown() {
			if l.name(row) == item {
				return row
			}
		}
		return -1
	})
}

// current returns the item under the cursor, or zero if there are no rows.
func (l *rows[T, K]) current() itemName[K] {
	if l.Shown() == 0 {
		return itemName[K]{}
	}
	return readProjection(l.element, func() itemName[K] { return l.name(l.cursor) })
}

// Selected returns the row under the cursor, or -1 if there are no rows.
func (l *rows[T, K]) Selected() int {
	if l.Shown() == 0 {
		return -1
	}
	return l.cursor
}

// Current returns the item under the cursor.
func (l *rows[T, K]) Current() (T, bool) { return l.At(l.Selected()) }

// PresentedCurrent returns the item under the cursor if the last frame written to the
// terminal showed it there. Use it for a key command about an item that the user sees.
func (l *rows[T, K]) PresentedCurrent() (T, bool) {
	if shown, ok := l.presentation.Presented(l.element); ok && shown.current == l.current() {
		return l.Current()
	}
	var zero T
	return zero, false
}

// Select moves the cursor to a row, clamped to the rows there are. In a [Select] it asks
// for the answer of that row, and the cursor follows the answer.
func (l *rows[T, K]) Select(row int) {
	requireMutable(l.element)
	next := l.clampRow(row)
	if l.choose != nil {
		l.choose(next)
		return
	}
	if l.moveTo(next) {
		l.notifyChange()
	}
}

// moveTo reports whether the cursor has moved. It notifies nobody.
func (l *rows[T, K]) moveTo(row int) bool {
	if row == l.cursor {
		return false
	}
	l.cursor = row
	l.revision++
	l.scroll.show(cursorTarget{})
	return true
}

// Move moves the cursor by n rows, and past the ends only if Wrap is set.
func (l *rows[T, K]) Move(n int) {
	l.Select(moveIndex(l.cursor, n, l.Shown(), l.wrap))
}

func (l *rows[T, K]) clampRow(row int) int { return min(max(row, 0), max(l.Shown()-1, 0)) }

// publish applies a prepared change, which returns the new order and the cursor's row in
// it. Code of the application runs only after everything it can read is in place. A waiting
// key sequence goes on if the cursor is still on the same item. publish returns false if a
// subscriber has already made another change.
func (l *rows[T, K]) publish(change func() (order []int, cursor int)) bool {
	current, row := l.current(), l.cursor
	l.order, l.cursor = change()
	l.cursor = l.clampRow(l.cursor)
	l.contentRevision++
	published := l.contentRevision
	if l.Shown() == 0 {
		l.scroll.toTop()
	} else if l.cursor != row {
		l.scroll.show(cursorTarget{})
	}
	if l.current() == current {
		l.notifyChange()
	} else {
		l.keys.reset(l.notifyChange)
	}
	return l.contentRevision == published
}

// Hit returns the row of the item that the last complete frame showed at a point of the
// control. It returns false beside the rows, before the first frame and for an item that has
// no row any more.
func (l *rows[T, K]) Hit(point image.Point) (int, bool) {
	spot := l.spotAt(l.presentation.Value(), point)
	return spot.row, spot.hit
}

func (l *rows[T, K]) handleEvent(event scene.Event) scene.EventResult {
	if mouse, ok := event.Input().(input.Mouse); ok {
		return event.Result(l.mouse(event, mouse))
	}
	return l.keys.Answer(event)
}

// Do runs an action and reports whether it was handled.
func (l *rows[T, K]) Do(action keymap.Action) bool {
	requireMutable(l.element)
	return l.navigate(action) || l.handles(l.Selected(), action)
}

func (l *rows[T, K]) handles(row int, action keymap.Action) bool {
	return l.handle != nil && l.handle(row, action)
}

// Error returns the error of the last request made by key or click, or of the last search
// of a [Picker]. It is shown below the rows until the next one.
func (l *rows[T, K]) Error() error { return l.feedback.err }

func (l *rows[T, K]) navigate(action keymap.Action) bool {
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
		// Moving against an end still scrolls to the cursor.
		l.scroll.publish(l.scroll.show(cursorTarget{}))
	}
	return true
}

func (l *rows[T, K]) mouse(event scene.Event, report input.Mouse) bool {
	if l.presentation.Value().tracked {
		defer l.element.Invalidate()
	}
	switch report.Action {
	case input.WheelUp, input.WheelDown:
		return l.wheel(report)
	case input.MouseDown:
		return l.press(event, report)
	case input.MouseDrag:
		return l.drag(event, report)
	case input.MouseUp:
		return l.release(event, report)
	default:
		tracked, _ := event.Read(&l.presentation, func(shown rowsFrame[K]) bool { return shown.tracked })
		return l.pointer.handle(event, report) && tracked
	}
}

// under returns the spot that the pointer was aimed at, if that is known.
func (l *rows[T, K]) under(event scene.Event, report input.Mouse) (rowSpot[K], bool) {
	return event.Read(&l.presentation, func(shown rowsFrame[K]) rowSpot[K] { return l.spotAt(shown, report.Pos) })
}

// spotAt returns the item that a frame showed at a point, with the row it has now.
func (l *rows[T, K]) spotAt(shown rowsFrame[K], point image.Point) rowSpot[K] {
	at := shown.at(point)
	if at < 0 {
		return rowSpot[K]{}
	}
	item := shown.items[at-shown.from]
	row := l.rowOf(item, at)
	if row < 0 {
		return rowSpot[K]{}
	}
	return rowSpot[K]{hit: true, item: item, row: row, action: shown.actionAt(point)}
}

func (l *rows[T, K]) wheel(report input.Mouse) bool {
	l.pointer.Left()
	if l.followSelection {
		l.Move(l.scroll.wheel.Accumulate(report))
		return true
	}
	return l.scroll.HandleWheel(report)
}

func (l *rows[T, K]) press(event scene.Event, report input.Mouse) bool {
	l.pointer.Left()
	spot, _ := l.under(event, report)
	if report.Button != input.ButtonLeft || !spot.hit || !l.pointer.handle(event, report) {
		return false
	}
	l.pressed = rowPress[K]{item: spot.item, action: spot.action, acts: true}
	l.Select(spot.row)
	return true
}

// drag goes on after a refresh, but not after a replacement of items without a key, which
// leaves nothing of what was pressed.
func (l *rows[T, K]) drag(event scene.Event, report input.Mouse) bool {
	if !l.pointer.handle(event, report) || !l.pressed.item.keyed && l.pressed.item.batch != l.batch {
		return false
	}
	spot, known := l.under(event, report)
	if !known || l.pressed.on(spot) {
		return true
	}
	l.pressed.acts = false
	if spot.hit {
		l.Select(spot.row)
	}
	return spot.hit
}

func (l *rows[T, K]) release(event scene.Event, report input.Mouse) bool {
	if !l.pointer.handle(event, report) {
		return false
	}
	if l.pointer.Clicked(input.ButtonLeft) {
		spot, _ := l.under(event, report)
		if action := cmp.Or(spot.action, l.click); l.pressed.on(spot) && action != "" {
			l.handles(spot.row, action)
		}
	}
	return true
}

// on reports whether the pointer has never left what was pressed.
func (p rowPress[K]) on(spot rowSpot[K]) bool {
	return p.acts && spot.item == p.item && spot.action == p.action
}

func (l *rows[T, K]) focusChanged(has bool) {
	if !has {
		l.pointer.Left()
		l.keys.reset(nil)
	}
}

func (l *rows[T, K]) Scroll() *Scroll { return &l.scroll }

// HeightForWidth is limited by MaxRows in [RowsConfig], plus a row for an error.
func (l *rows[T, K]) HeightForWidth(width int) int {
	lines := l.lay(width).lines
	if l.maxRows > 0 {
		lines = min(lines, l.maxRows)
	}
	return layout.Sum(lines, feedbackRows(l.Error()))
}

func (l *rows[T, K]) Draw(frame scene.Frame) { l.DrawRows(frame, l.painter) }

// DrawRows draws the rows with a painter made for this frame, for example one that aligns
// columns across all rows. Nil uses the control's own painter. It panics unless the control
// is mounted in the scene of frame.
func (l *rows[T, K]) DrawRows(frame scene.Frame, paint RowPainter[T]) {
	requireProjection(l.element, frame)
	l.draw(feedbackFrame(frame, l.Error(), l.Look()), paint)
}

func (l *rows[T, K]) draw(frame scene.Frame, paint RowPainter[T]) {
	if paint == nil {
		paint = l.paint
	}
	width, height := frame.Size()
	laid := l.lay(width)
	scroll := l.scroll.stage(frame, laid.lines, height, func(target any, from scrollGeometry) scrollGeometry {
		return l.placeTarget(laid, target, from)
	})
	selected := l.Selected()
	if l.followSelection && selected >= 0 {
		line := laid.area(selected).Min.Y
		scroll.Reveal(line, line)
	}
	l.pointer.Stage(frame, frame.Bounds())
	shown := rowsFrame[K]{rowLayout: laid, visible: frame.Visible(), window: height, first: scroll.Offset()}
	shown.from = laid.firstFrom(shown.first + shown.visible.Min.Y)
	shown.items = make([]itemName[K], 0, min(shown.visible.Dy(), laid.lines))
	look, at := l.Look(), shown.from
	var pointer rowPointer
	var item itemName[K]
	var row Row[T]
	read := func() { item, row = l.name(at), l.row(at) }
	for ; at < l.Shown() && shown.area(at).Min.Y < shown.visible.Max.Y; at++ {
		area := shown.area(at)
		l.element.ReadOnly(read)
		shown.items = append(shown.items, item)
		if at == selected && area.Overlaps(shown.visible) {
			shown.current = item
		}
		l.point(&pointer, item, area)
		paint(RowView{View: frame.Sub(area).View, Look: look, pointer: &pointer}, row)
	}
	shown.targets, shown.tracked = pointer.targets, pointer.asked
	l.presentation.Stage(frame, shown)
}

// point uses the layout of the frame being drawn, so that a row which scrolls under a
// resting pointer shows what a press would reach.
func (l *rows[T, K]) point(pointer *rowPointer, item itemName[K], area image.Rectangle) {
	at, _ := l.pointer.Position()
	pointer.origin, pointer.at = area.Min, at.Sub(area.Min)
	pointer.over, pointer.claimed = l.pointer.Over() && at.In(area), false
	pointer.pressed = l.pointer.Pressing() && l.pressed.acts && l.pressed.item == item
	pointer.action = l.pressed.action
}

// placeTarget gets the committed layout between frames and the new one while drawing.
func (l *rows[T, K]) placeTarget(laid rowLayout, target any, from scrollGeometry) scrollGeometry {
	if target != (cursorTarget{}) {
		return placeRows(target, from)
	}
	from.layout(laid.lines, from.window)
	if selected := l.Selected(); selected >= 0 {
		line := laid.area(selected).Min.Y
		from.revealRange(line, line)
	}
	return from
}

// rowGap is the space between items that share a line.
const rowGap = 2

func (l *rows[T, K]) lay(width int) rowLayout {
	width = max(width, 0)
	laid := rowLayout{width: width, lines: l.Shown()}
	if l.columns == nil || laid.lines == 0 {
		return laid
	}
	laid.areas = make([]image.Rectangle, l.Shown())
	at := image.Point{}
	for row := range laid.areas {
		columns := min(l.columns(l.text(l.items[l.place(row)])), width)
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
func (l *rows[T, K]) Subscribe(callback func()) func() {
	if callback == nil {
		panic("base: nil rows subscriber")
	}
	return l.changes.add(func(struct{}) { callback() })
}

func (l *rows[T, K]) notifyChange() {
	if l.holding {
		l.owed = true
		return
	}
	l.changes.publish(struct{}{}, l.element.Invalidate)
}

// inOneChange notifies once, after all that change does to the rows, even if it panics.
func (l *rows[T, K]) inOneChange(change func()) {
	if l.holding {
		change()
		return
	}
	l.holding = true
	defer func() {
		owed := l.owed
		l.holding, l.owed = false, false
		if owed {
			l.notifyChange()
		}
	}()
	change()
}

// Row returns the configured painter, or nil for the default.
func (l *rows[T, K]) Row() RowPainter[T] { return l.painter }

func (l *rows[T, K]) SetRow(value RowPainter[T]) {
	setting.Replace(l.element, &l.painter, value)
}

func (l *rows[T, K]) MaxRows() int { return l.maxRows }

// SetMaxRows limits the height the control asks for. Zero means no limit, and a negative
// limit panics.
func (l *rows[T, K]) SetMaxRows(value int) {
	requireNonNegative("MaxRows", value)
	setting.Assign(l.element, &l.maxRows, value)
}

func (l *rows[T, K]) Wrap() bool { return l.wrap }

func (l *rows[T, K]) SetWrap(value bool) {
	setting.Assign(l.element, &l.wrap, value)
}

func (l *rows[T, K]) contentVersion() scene.ContentVersion {
	return scene.ContentVersion{Revision: l.contentRevision}
}
