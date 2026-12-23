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

// rows shows items in rows, inside every control that does. It has the items as the
// caller gave them, which of them have a row and where that is, the row the cursor is
// on, and the keys, pointer and scrolling that address rows. The control around it
// decides what a row means and prepares replacements; rows publishes them.
type rows[T any] struct {
	rowsPolicy[T]
	dress
	changes subscriptions[struct{}]
	keys    *Bindings

	text                  func(T) string
	painter               RowPainter[T]
	maxRows               int
	wrap, followSelection bool
	// feedback is what became of the latest request a reader made through a row.
	feedback requestFeedback

	// items is the source and is never reordered. order holds the place in it of each
	// row's item; nil gives every item its own place. Narrowing, sorting and closing a
	// branch replace order alone, so nothing has to be put back to undo them.
	items  []T
	order  []int
	cursor int

	// revision identifies the item under the cursor. Keys act on that item, so moving
	// the cursor revokes a sequence still waiting without changing row addresses.
	revision        uint64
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
	// columns is how much of a line an item that reads as text takes, for items that
	// follow one another across the width. Without it each has a line of its own.
	columns func(text string) int
	// handle runs an action on a row and reports whether it was one of the control's.
	handle func(row int, action keymap.Action) bool
	// click is the action a click on a row runs. Empty leaves a click to the cursor.
	click keymap.Action
	// choose asks for a row where the cursor shows an answer kept elsewhere, and moves
	// only with that answer.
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

// attach connects the rows to the element that presents them and to the keys that act
// on the item under the cursor.
func (l *rows[T]) attach(element scene.Element, keys bindingsConfig) {
	l.element, l.scroll.element = element, element
	l.scroll.place = func(target any, from scrollGeometry) scrollGeometry {
		return l.placeTarget(l.lay(l.presentation.Value().width), target, from)
	}
	keys.element, keys.subject = element, func() uint64 { return l.revision }
	l.keys = newBindings(keys)
}

// present builds the element of a control that is nothing but its rows. The control
// supplies its key, semantics and actions.
func (l *rows[T]) present(config scene.ElementConfig, keys bindingsConfig) {
	semantics := config.Semantics
	config.Semantics = func() scene.Semantic { return withFeedback(semantics(), l.Error()) }
	config.Measure, config.Paint, config.Content = layout.MeasureRows(l.HeightForWidth), l.Draw, l.contentVersion
	config.Handle, config.Focusable, config.FocusChanged = l.handleEvent, always, l.focusChanged
	l.attach(scene.NewElement(config), keys)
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
	return l.items[l.place(row)], true
}

// RowAt is a row as its painter sees it, and whether there is one. Reading it calls
// the application for what its item reads as.
func (l *rows[T]) RowAt(row int) (Row[T], bool) {
	if row < 0 || row >= l.Shown() {
		return Row[T]{}, false
	}
	return readProjection(l.element, func() Row[T] { return l.row(row) }), true
}

// row reads an existing row. Callers hold the element read-only, because reading an
// item can run its owner's callbacks.
func (l *rows[T]) row(at int) Row[T] {
	place := l.place(at)
	item := l.items[place]
	row := Row[T]{Item: item, Text: l.text(item), At: at, Selected: at == l.cursor}
	if l.describe == nil {
		return row
	}
	return l.describe(place, row)
}

// place is where among the items the one on an existing row is.
func (l *rows[T]) place(row int) int {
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
	if ok && p.contentRevision == l.contentRevision && p.selected == l.Selected() && p.shows(p.selected) {
		return l.At(p.selected)
	}
	var zero T
	return zero, false
}

// Select moves the cursor to a row, clamped to those there are. In a control whose
// cursor is its answer this asks for that answer, as a reader moving there does.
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

// moveTo puts the cursor on an existing row without telling anyone, and reports
// whether that moved it.
func (l *rows[T]) moveTo(row int) bool {
	if row == l.cursor {
		return false
	}
	l.cursor = row
	l.revision++
	l.scroll.show(cursorTarget{})
	return true
}

// Move shifts the cursor by n rows, crossing the ends only if asked to.
func (l *rows[T]) Move(n int) {
	l.Select(moveIndex(l.cursor, n, l.Shown(), l.wrap))
}

func (l *rows[T]) clampRow(row int) int { return min(max(row, 0), max(l.Shown()-1, 0)) }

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

// Hit returns the row at a point in the control's local coordinates, using the visible
// area and scroll position of its last complete frame. Clipped points and blank cells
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
	return l.keys.Answer(event)
}

// Do runs an action by name and reports whether anything took it: movement first, then
// what the control does with the item under the cursor.
func (l *rows[T]) Do(action keymap.Action) bool {
	requireMutable(l.element)
	return l.navigate(action) || l.handles(l.Selected(), action)
}

func (l *rows[T]) handles(row int, action keymap.Action) bool {
	return l.handle != nil && l.handle(row, action)
}

// Error is what went wrong with the latest request a key or a click made through a
// row, or with the latest search of a [Picker]. It is shown below the rows until the
// next one.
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

// mouse settles report against the rows the reader pointed at.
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
			l.handles(spot.row, action)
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

// HeightForWidth is every row up to [RowsConfig.MaxRows], and one more for an error
// below them.
func (l *rows[T]) HeightForWidth(width int) int {
	lines := l.lay(width).lines
	if l.maxRows > 0 {
		lines = min(lines, l.maxRows)
	}
	return layout.Sum(lines, feedbackRows(l.Error()))
}

func (l *rows[T]) Draw(frame scene.Frame) { l.DrawRows(frame, l.painter) }

// DrawRows paints the rows with a painter of this frame's own, for an appearance that
// lays its rows out together. Nil draws them as the control does by default. Selection,
// scrolling and pointer routing stay with the control.
// It panics unless the control is mounted in the frame's scene outside read-only
// projection.
func (l *rows[T]) DrawRows(frame scene.Frame, paint RowPainter[T]) {
	requireProjection(l.element, frame)
	l.draw(feedbackFrame(frame, l.Error(), l.Look()), paint)
}

// draw paints and stages the visible rows in a frame its caller has admitted.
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

// point says how the pointer stands to one row of the frame being drawn. The frame's own
// layout decides, so a row that scrolls under a resting pointer shows what a press
// there would reach.
func (l *rows[T]) point(pointer *rowPointer, row int, area image.Rectangle) {
	at, _ := l.pointer.Position()
	pointer.origin, pointer.at = area.Min, at.Sub(area.Min)
	pointer.over, pointer.claimed = l.pointer.Over() && at.In(area), false
	pointer.pressed = l.pointer.Pressing() && l.pressed.row == row
	pointer.action = l.pressed.action
}

// placeTarget finds the cursor on the lines of one width, the committed one between
// frames and the candidate's while drawing.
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

// rowGap separates items that share a line.
const rowGap = 2

// lay finds where the rows stand at a width. An item that follows others takes the next
// line when it no longer fits on theirs.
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

// rowLayout is where the rows stand among the lines of one width.
type rowLayout struct {
	width, lines int
	// areas is where each row stands when rows share lines. Without it a row has the
	// line of its own number.
	areas []image.Rectangle
}

func (r rowLayout) area(row int) image.Rectangle {
	if r.areas == nil {
		return grid.Area(0, row, r.width, 1)
	}
	return r.areas[row]
}

// firstFrom is the first row on a line or after it.
func (r rowLayout) firstFrom(line int) int {
	if r.areas == nil {
		return line
	}
	row, _ := slices.BinarySearchFunc(r.areas, line, func(area image.Rectangle, line int) int {
		return cmp.Compare(area.Min.Y, line)
	})
	return row
}

// rowAt is the row at a point among the lines, or -1.
func (r rowLayout) rowAt(point image.Point) int {
	if r.areas != nil {
		return slices.IndexFunc(r.areas, point.In)
	}
	if point.Y < 0 || point.Y >= r.lines {
		return -1
	}
	return point.Y
}

// rowSpot is a row and the action of the target on it that a point reached, empty for
// the row itself.
type rowSpot struct {
	row    int
	action keymap.Action
}

// rowsFrame is what one frame showed: the lines from first on, in visible.
type rowsFrame struct {
	rowLayout
	contentRevision         uint64
	visible                 image.Rectangle
	window, first, selected int
	targets                 []rowTarget
	// tracked says that a painter asked about the pointer, so moving it changes the frame.
	tracked bool
}

// area is where the frame has a row, which may be outside what is visible.
func (f rowsFrame) area(row int) image.Rectangle {
	return f.rowLayout.area(row).Sub(image.Pt(0, f.first))
}

func (f rowsFrame) shows(row int) bool { return row >= 0 && f.area(row).Overlaps(f.visible) }

// spot is what a point reached in this frame, unless the rows have changed since.
func (f rowsFrame) spot(point image.Point, revision uint64) (rowSpot, bool) {
	if f.contentRevision != revision || !point.In(f.visible) {
		return rowSpot{}, false
	}
	spot := rowSpot{row: f.rowAt(point.Add(image.Pt(0, f.first)))}
	if spot.row < 0 {
		return rowSpot{}, false
	}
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
		panic("base: nil rows subscriber")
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

func (l *rows[T]) MaxRows() int { return l.maxRows }

// SetMaxRows changes how many rows the control asks for at most. Zero asks for every
// one. It panics for a negative limit.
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
