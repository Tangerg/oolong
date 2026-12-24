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
// prepares the changes and gives a row its meaning.
type rows[T any] struct {
	rowsPolicy[T]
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
	// change only order, so there is nothing to put back.
	items  []T
	order  []int
	cursor int

	// revision changes whenever another item is under the cursor, which ends a key sequence
	// begun on the old one.
	revision        uint64
	contentRevision uint64

	scroll Scroll
	// presentation is what the last complete frame showed. Paging, pointer and keys all go
	// by it.
	presentation scene.Snapshot[rowsFrame]
	pointer      Pointer
	// pressed is where a left press began. A drag to another place clears it, so that a
	// press which moved the cursor does not also act.
	pressed rowSpot
}

// rowsPolicy is what a control adds to its rows. Every field may be nil.
type rowsPolicy[T any] struct {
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

func (l *rows[T]) configure(config RowsConfig[T], policy rowsPolicy[T]) {
	requireNonNegative("MaxRows", config.MaxRows)
	l.rowsPolicy = policy
	l.text, l.painter, l.source = config.Text, config.Row, config.Look
	l.maxRows, l.wrap, l.followSelection = config.MaxRows, config.Wrap, config.FollowSelection
	if l.text == nil {
		l.text = func(T) string { return "" }
	}
}

func (l *rows[T]) attach(element scene.Element, keys bindingsConfig) {
	l.element, l.scroll.element = element, element
	l.scroll.place = func(target any, from scrollGeometry) scrollGeometry {
		return l.placeTarget(l.lay(l.presentation.Value().width), target, from)
	}
	keys.element, keys.subject = element, func() uint64 { return l.revision }
	l.keys = newBindings(keys)
}

func (l *rows[T]) present(config scene.ElementConfig, keys bindingsConfig) {
	semantics := config.Semantics
	config.Semantics = func() scene.Semantic { return withFeedback(semantics(), l.Error()) }
	config.Measure, config.Paint, config.Content = layout.MeasureRows(l.HeightForWidth), l.Draw, l.contentVersion
	config.Handle, config.Focusable, config.FocusChanged = l.handleEvent, always, l.focusChanged
	l.attach(scene.NewElement(config), keys)
}

func (l *rows[T]) Element() scene.Element { return l.element }

// Bindings uses the default keys of the control until a map is set.
func (l *rows[T]) Bindings() *Bindings { return l.keys }

// Items returns a copy of all items in the given order, with or without a row.
func (l *rows[T]) Items() []T { return slices.Clone(l.items) }

// Len counts all items, with or without a row.
func (l *rows[T]) Len() int { return len(l.items) }

// Shown returns the number of rows.
func (l *rows[T]) Shown() int {
	if l.order == nil {
		return len(l.items)
	}
	return len(l.order)
}

func (l *rows[T]) At(row int) (T, bool) {
	if row < 0 || row >= l.Shown() {
		var zero T
		return zero, false
	}
	return l.items[l.place(row)], true
}

// RowAt returns the row as a [RowPainter] gets it.
func (l *rows[T]) RowAt(row int) (Row[T], bool) {
	if row < 0 || row >= l.Shown() {
		return Row[T]{}, false
	}
	return readProjection(l.element, func() Row[T] { return l.row(row) }), true
}

// row runs callbacks of the application, so the caller must hold the element read-only.
func (l *rows[T]) row(at int) Row[T] {
	place := l.place(at)
	item := l.items[place]
	row := Row[T]{Item: item, Text: l.text(item), At: at, Selected: at == l.cursor}
	if l.describe == nil {
		return row
	}
	return l.describe(place, row)
}

// place returns the index of a row's item in items.
func (l *rows[T]) place(row int) int {
	if l.order == nil {
		return row
	}
	return l.order[row]
}

// Selected returns the row under the cursor, or -1 if there are no rows.
func (l *rows[T]) Selected() int {
	if l.Shown() == 0 {
		return -1
	}
	return l.cursor
}

// Current returns the item under the cursor.
func (l *rows[T]) Current() (T, bool) { return l.At(l.Selected()) }

// PresentedCurrent returns the item under the cursor if the last frame written to the
// terminal showed it there. Use it for a key command about an item that the user sees.
func (l *rows[T]) PresentedCurrent() (T, bool) {
	p, ok := l.presentation.Presented(l.element)
	if ok && p.contentRevision == l.contentRevision && p.selected == l.Selected() && p.shows(p.selected) {
		return l.At(p.selected)
	}
	var zero T
	return zero, false
}

// Select moves the cursor to a row, clamped to the rows there are. In a [Select] it asks
// for the answer of that row, and the cursor follows the answer.
func (l *rows[T]) Select(row int) {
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
func (l *rows[T]) moveTo(row int) bool {
	if row == l.cursor {
		return false
	}
	l.cursor = row
	l.revision++
	l.scroll.show(cursorTarget{})
	return true
}

// Move moves the cursor by n rows, and past the ends only if Wrap is set.
func (l *rows[T]) Move(n int) {
	l.Select(moveIndex(l.cursor, n, l.Shown(), l.wrap))
}

func (l *rows[T]) clampRow(row int) int { return min(max(row, 0), max(l.Shown()-1, 0)) }

// publish applies a prepared change, which returns the new order and the cursor's row in
// it. Code of the application runs only after everything it can read is in place, and a
// waiting key sequence ends. publish returns false if a subscriber has already made another
// change.
func (l *rows[T]) publish(change func() (order []int, cursor int)) bool {
	return l.keys.reset(func() {
		before := l.cursor
		l.order, l.cursor = change()
		l.cursor = l.clampRow(l.cursor)
		l.contentRevision++
		l.revision++
		l.pointer.Left()
		if l.Shown() == 0 {
			l.scroll.toTop()
		} else if l.cursor != before {
			l.scroll.show(cursorTarget{})
		}
		l.notifyChange()
	})
}

// Hit returns the row under a point of the control, as the last complete frame showed it.
// It returns false beside the rows, before the first frame and after a change of the rows.
func (l *rows[T]) Hit(point image.Point) (int, bool) {
	spot := l.presentation.Value().spot(point, l.contentRevision)
	return spot.row, spot.hit
}

func (l *rows[T]) handleEvent(event scene.Event) scene.EventResult {
	if mouse, ok := event.Input().(input.Mouse); ok {
		return event.Result(l.mouse(event, mouse))
	}
	return l.keys.Answer(event)
}

// Do runs an action and reports whether it was handled.
func (l *rows[T]) Do(action keymap.Action) bool {
	requireMutable(l.element)
	return l.navigate(action) || l.handles(l.Selected(), action)
}

func (l *rows[T]) handles(row int, action keymap.Action) bool {
	return l.handle != nil && l.handle(row, action)
}

// Error returns the error of the last request made by key or click, or of the last search
// of a [Picker]. It is shown below the rows until the next one.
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
		// Moving against an end still scrolls to the cursor.
		l.scroll.publish(l.scroll.show(cursorTarget{}))
	}
	return true
}

func (l *rows[T]) mouse(event scene.Event, report input.Mouse) bool {
	if l.presentation.Value().tracked {
		defer l.element.Invalidate()
	}
	switch report.Action {
	case input.WheelUp, input.WheelDown:
		return l.wheel(event, report)
	case input.MouseDown:
		return l.press(event, report)
	case input.MouseDrag:
		return l.drag(event, report)
	case input.MouseUp:
		return l.release(event, report)
	default:
		tracked, _ := event.Read(&l.presentation, func(shown rowsFrame) bool { return shown.tracked })
		return l.pointer.handle(event, report) && tracked
	}
}

// under returns the spot that the pointer was aimed at.
func (l *rows[T]) under(event scene.Event, report input.Mouse) rowSpot {
	spot, _ := event.Read(&l.presentation, func(shown rowsFrame) rowSpot {
		return shown.spot(report.Pos, l.contentRevision)
	})
	return spot
}

func (l *rows[T]) wheel(event scene.Event, report input.Mouse) bool {
	over, _ := event.Read(&l.presentation, func(shown rowsFrame) bool { return report.Pos.In(shown.visible) })
	if !over {
		return false
	}
	l.pointer.Left()
	if l.followSelection {
		l.Move(l.scroll.wheel.Accumulate(report))
		return true
	}
	return l.scroll.HandleWheel(report)
}

func (l *rows[T]) press(event scene.Event, report input.Mouse) bool {
	l.pointer.Left()
	spot := l.under(event, report)
	if report.Button != input.ButtonLeft || !spot.hit || !l.pointer.handle(event, report) {
		return false
	}
	l.pressed = spot
	l.Select(spot.row)
	return true
}

func (l *rows[T]) drag(event scene.Event, report input.Mouse) bool {
	if !l.pointer.handle(event, report) {
		return false
	}
	spot := l.under(event, report)
	if spot != l.pressed {
		l.pressed = rowSpot{}
	}
	if spot.hit {
		l.Select(spot.row)
	}
	return spot.hit
}

func (l *rows[T]) release(event scene.Event, report input.Mouse) bool {
	if !l.pointer.handle(event, report) {
		return false
	}
	if l.pointer.Clicked(input.ButtonLeft) {
		spot := l.under(event, report)
		if action := cmp.Or(spot.action, l.click); spot.hit && spot == l.pressed && action != "" {
			l.handles(spot.row, action)
		}
	}
	return true
}

func (l *rows[T]) focusChanged(has bool) {
	if !has {
		l.pointer.Left()
		l.keys.reset(nil)
	}
}

func (l *rows[T]) Scroll() *Scroll { return &l.scroll }

// HeightForWidth is limited by MaxRows in [RowsConfig], plus a row for an error.
func (l *rows[T]) HeightForWidth(width int) int {
	lines := l.lay(width).lines
	if l.maxRows > 0 {
		lines = min(lines, l.maxRows)
	}
	return layout.Sum(lines, feedbackRows(l.Error()))
}

func (l *rows[T]) Draw(frame scene.Frame) { l.DrawRows(frame, l.painter) }

// DrawRows draws the rows with a painter made for this frame, for example one that aligns
// columns across all rows. Nil uses the control's own painter. It panics unless the control
// is mounted in the scene of frame.
func (l *rows[T]) DrawRows(frame scene.Frame, paint RowPainter[T]) {
	requireProjection(l.element, frame)
	l.draw(feedbackFrame(frame, l.Error(), l.Look()), paint)
}

func (l *rows[T]) draw(frame scene.Frame, paint RowPainter[T]) {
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
	shown := rowsFrame{
		rowLayout: laid, contentRevision: l.contentRevision, visible: frame.Visible(),
		window: height, first: scroll.Offset(), selected: selected,
	}
	look := l.Look()
	var pointer rowPointer
	for at := laid.firstFrom(shown.first + shown.visible.Min.Y); at < l.Shown() && shown.area(at).Min.Y < shown.visible.Max.Y; at++ {
		area := shown.area(at)
		l.point(&pointer, at, area)
		row := readProjection(l.element, func() Row[T] { return l.row(at) })
		paint(RowView{View: frame.Sub(area).View, Look: look, pointer: &pointer}, row)
	}
	shown.targets, shown.tracked = pointer.targets, pointer.asked
	l.presentation.Stage(frame, shown)
}

// point uses the layout of the frame being drawn, so that a row which scrolls under a
// resting pointer shows what a press would reach.
func (l *rows[T]) point(pointer *rowPointer, row int, area image.Rectangle) {
	at, _ := l.pointer.Position()
	pointer.origin, pointer.at = area.Min, at.Sub(area.Min)
	pointer.over, pointer.claimed = l.pointer.Over() && at.In(area), false
	pointer.pressed = l.pointer.Pressing() && l.pressed.hit && l.pressed.row == row
	pointer.action = l.pressed.action
}

// placeTarget gets the committed layout between frames and the new one while drawing.
func (l *rows[T]) placeTarget(laid rowLayout, target any, from scrollGeometry) scrollGeometry {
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

func (l *rows[T]) lay(width int) rowLayout {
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

// rowSpot is the row at a point and, if the point is on a target, the action of the
// target. Without a hit it is zero.
type rowSpot struct {
	hit    bool
	row    int
	action keymap.Action
}

// rowsFrame is what one frame showed. first is the line at the top.
type rowsFrame struct {
	rowLayout
	contentRevision         uint64
	visible                 image.Rectangle
	window, first, selected int
	targets                 []rowTarget
	// tracked is set if a painter asked about the pointer, so that the frame depends on it.
	tracked bool
}

func (f rowsFrame) area(row int) image.Rectangle {
	return f.rowLayout.area(row).Sub(image.Pt(0, f.first))
}

func (f rowsFrame) shows(row int) bool { return row >= 0 && f.area(row).Overlaps(f.visible) }

// spot hits nothing if the rows have changed since the frame.
func (f rowsFrame) spot(point image.Point, revision uint64) rowSpot {
	if f.contentRevision != revision || !point.In(f.visible) {
		return rowSpot{}
	}
	row := f.rowAt(point.Add(image.Pt(0, f.first)))
	if row < 0 {
		return rowSpot{}
	}
	spot := rowSpot{hit: true, row: row}
	if i := slices.IndexFunc(f.targets, func(target rowTarget) bool { return point.In(target.area) }); i >= 0 {
		spot.action = f.targets[i].action
	}
	return spot
}

// Subscribe calls callback on the UI goroutine after every change of the rows or the
// cursor. The result ends the subscription. A nil callback panics.
func (l *rows[T]) Subscribe(callback func()) func() {
	if callback == nil {
		panic("base: nil rows subscriber")
	}
	return l.changes.add(func(struct{}) { callback() })
}

func (l *rows[T]) notifyChange() {
	if l.holding {
		l.owed = true
		return
	}
	l.changes.publish(struct{}{}, l.element.Invalidate)
}

// inOneChange notifies once, after all that change does to the rows, even if it panics.
func (l *rows[T]) inOneChange(change func()) {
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
func (l *rows[T]) Row() RowPainter[T] { return l.painter }

func (l *rows[T]) SetRow(value RowPainter[T]) {
	setting.Replace(l.element, &l.painter, value)
}

func (l *rows[T]) MaxRows() int { return l.maxRows }

// SetMaxRows limits the height the control asks for. Zero means no limit, and a negative
// limit panics.
func (l *rows[T]) SetMaxRows(value int) {
	requireNonNegative("MaxRows", value)
	setting.Assign(l.element, &l.maxRows, value)
}

func (l *rows[T]) Wrap() bool { return l.wrap }

func (l *rows[T]) SetWrap(value bool) {
	setting.Assign(l.element, &l.wrap, value)
}

func (l *rows[T]) contentVersion() scene.ContentVersion {
	return scene.ContentVersion{Revision: l.contentRevision}
}
