package base

import (
	"image"
	"slices"
	"strconv"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/retention"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// List owns one-row items, selection and scrolling. Moving the cursor keeps it
// visible; Row supplies appearance. Construct it with [NewList]. A List must not be
// copied after first use.
type List[T any] struct {
	rows[T]
}

// rows is what every list-shaped controller shares: owned items, the cursor,
// scrolling, pointer routing and navigation keys. The controller that embeds it
// supplies the one element its scene sees, so no collaborator can construct a second
// identity for the same rows. A controller with its own replacement policy, such as
// Table's sort, shadows SetItems.
type rows[T any] struct {
	changes subscriptions[struct{}]
	element scene.Element

	// items are private so replacing them cannot bypass selection clamping or leave
	// committed routing totals describing a collection the list no longer owns.
	items []T
	// Indices distinguish equal items for row appearance. Callbacks run during drawing
	// and must be observationally pure.
	rowPainter func(v grid.View, at int, item T, selected bool)
	keys       *Bindings
	// Wrap enables movement across the ends; the default stops at each end.
	wrap     bool
	activate func(at int, item T)
	indexOf  func(T, []T) int
	// pressedRow is the row a captured left press began on. A drag to another row
	// clears it, so a press that moved the cursor cannot also activate.
	pressedRow      int
	pressedAction   keymap.Action
	interactive     func(grid.View, int, T, RowState) []RowTarget
	onAction        func(int, T, keymap.Action)
	followSelection bool

	// version identifies the item under the cursor. Keys act on that item, so moving
	// the cursor revokes a sequence still waiting without changing row addresses.
	version         *byte
	contentRevision uint64
	selected        int
	scroll          Scroll
	// presentation is the committed window and first visible row. Both are routing
	// geometry: a page and a press must refer to the same complete frame.
	presentation scene.Snapshot[listPresentation]
	pointer      Pointer
}

// RowTarget is a local hit region within one painted row. Later targets take
// precedence. A blank action is the row's ordinary activation.
type RowTarget struct {
	Area   image.Rectangle
	Action keymap.Action
}

// RowState describes the cursor and pointer relative to one row.
type RowState struct {
	Selected, Hovered, Pressed bool
	HoverAction, PressAction   keymap.Action
}

type ListConfig[T any] struct {
	// InteractiveRow paints a row and returns its targets in row coordinates.
	// Its targets are admitted with the frame. It is exclusive with Row.
	InteractiveRow func(grid.View, int, T, RowState) []RowTarget
	// Action receives a press and release on the same row target.
	Action func(int, T, keymap.Action)
	// FollowSelection keeps the cursor visible through resize and moves the
	// cursor with the wheel instead of scrolling independently.
	FollowSelection bool
	Items           []T
	Row             func(grid.View, int, T, bool)
	// Keys of nil uses [DefaultListKeys].
	Keys *keymap.Map
	Wrap bool
	// Activate opens or chooses an item: the [Activate] key on the item under the
	// cursor, or a click that presses and releases the same row. It runs on the UI
	// owner and may change the list. Nil leaves the list to selection alone, and
	// the activation key falls through to the containing control.
	Activate func(at int, item T)
	// Same reports whether two items are one item, so replacing the items keeps the
	// cursor on that item wherever it moved. Nil keeps the cursor's index. It must
	// be observationally pure; [Equal] compares comparable values.
	Same func(a, b T) bool
}

// NewList panics when both Row and InteractiveRow supply a painter.
func NewList[T any](config ListConfig[T]) *List[T] {
	l := &List[T]{}
	element := scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(l.HeightForWidth), Paint: l.Draw,
		Handle: l.handleEvent, Focusable: always, FocusChanged: l.focusChanged,
		Content: l.contentVersion,
		Semantics: func() scene.Semantic {
			return scene.Semantic{Role: scene.RoleList, Value: strconv.Itoa(l.Selected())}
		}, Actions: append(collectionActions(&l.rows, unchangedItem[T]), collectionActivateAction(&l.rows)),
	})
	l.configure(element, config)
	l.bind(config.Keys, listKeys, l.keyAction)
	l.SetItems(config.Items)
	return l
}

// configure installs the settings a [ListConfig] shares with every list-shaped
// controller, under the one element that controller built.
func (l *rows[T]) configure(element scene.Element, config ListConfig[T]) {
	if config.InteractiveRow != nil && config.Row != nil {
		panic("base: list has two row painters")
	}
	l.element, l.scroll.element, l.scroll.place = element, element, l.placeTarget
	l.rowPainter, l.wrap, l.activate = config.Row, config.Wrap, config.Activate
	l.interactive, l.onAction, l.followSelection = config.InteractiveRow, config.Action, config.FollowSelection
	if same := config.Same; same != nil {
		l.indexOf = func(current T, items []T) int {
			return readProjection(l.element, func() int {
				return slices.IndexFunc(items, func(item T) bool { return same(current, item) })
			})
		}
	}
}

// bind connects the keys that run do on the item under the cursor.
func (l *rows[T]) bind(keys *keymap.Map, defaults func() *keymap.Map, do func(keymap.Action) bool) {
	l.keys = newBindings(bindingsConfig{
		element: l.element, keys: keys, defaults: defaults, do: do,
		subject: func() *byte { return l.version },
	})
}

func (l *rows[T]) Element() scene.Element { return l.element }

// Bindings reads the control's default keys until a map is set.
func (l *rows[T]) Bindings() *Bindings { return l.keys }

// Selected is the index under the cursor, or -1 for an empty list.
func (l *rows[T]) Selected() int {
	if len(l.items) == 0 {
		return -1
	}
	return l.selected
}

// Current is the item under the cursor, and whether there was one.
func (l *rows[T]) Current() (T, bool) {
	i := l.Selected()
	if i < 0 {
		var zero T
		return zero, false
	}
	return l.items[i], true
}

// PresentedCurrent returns the selection only if the last written frame showed
// this row selected in the current collection. Use it for keyboard commands
// targeting a visible item. Current remains independent of presentation.
func (l *rows[T]) PresentedCurrent() (T, bool) {
	p, ok := l.presentation.Presented(l.element)
	if ok && p.contentRevision == l.contentRevision && p.selected == l.Selected() && !p.visible.Empty() {
		if row := p.selected - p.first; row >= p.visible.Min.Y && row < p.visible.Max.Y {
			return l.At(p.selected)
		}
	}
	var zero T
	return zero, false
}

// Select moves the cursor to an index, clamped to the list.
func (l *rows[T]) Select(i int) {
	requireMutable(l.element)
	next := l.clampIndex(i)
	if next != l.selected {
		l.selected = next
		l.version = new(byte)
		l.scroll.show(cursorTarget{})
		l.notifyChange()
	}
}

// Move shifts the selection by n items, wrapping only if asked to.
func (l *rows[T]) Move(n int) {
	if len(l.items) == 0 {
		return
	}
	l.Select(moveIndex(l.selected, n, len(l.items), l.wrap))
}

// SetItems copies the replacement collection and clamps selection by index. Pointer
// routing waits for its next complete frame so old geometry cannot select new items.
func (l *rows[T]) SetItems(items []T) {
	requireMutable(l.element)
	at := l.followed(items, l.selected)
	l.keys.reset(func() {
		l.installItems(own(l.items, items), at)
		l.notifyChange()
	})
}

// followed is where the cursor belongs among items: on the item Same identifies
// with the one under the cursor now, or at fallback when nothing identifies it.
func (l *rows[T]) followed(items []T, fallback int) int {
	current, ok := l.Current()
	if ok && l.indexOf != nil {
		if i := l.indexOf(current, items); i >= 0 {
			return i
		}
	}
	return fallback
}

// installItems takes an owned slice after admission. A composed control can
// settle its own state before publishing the new rows, cursor and routing identity.
func (l *rows[T]) installItems(items []T, selected int) {
	l.contentRevision++
	l.version = new(byte)
	l.pointer.Left()
	l.items = retention.Trim(items)
	next := l.clampIndex(selected)
	if len(l.items) == 0 {
		l.scroll.toTop()
	} else if next != l.selected {
		l.scroll.show(cursorTarget{})
	}
	l.selected = next
}

// Items returns a copy of the items in list order.
func (l *rows[T]) Items() []T {
	return slices.Clone(l.items)
}

func (l *rows[T]) Len() int {
	return len(l.items)
}

func (l *rows[T]) At(index int) (T, bool) {
	items := l.items
	if index >= 0 && index < len(items) {
		return items[index], true
	}
	var zero T
	return zero, false
}

// Hit returns the item index at point in the list's local coordinates, using the
// visible area and scroll position of its last complete frame. Clipped points and
// blank rows miss. Before the first draw, or after SetItems until a replacement
// frame commits, no point hits. Hit changes neither selection nor scrolling.
func (l *rows[T]) Hit(point image.Point) (int, bool) {
	return l.presentation.Value().hit(point, l.contentRevision)
}

func (l *rows[T]) handleEvent(event scene.Event) scene.EventResult {
	if mouse, ok := event.Input().(input.Mouse); ok {
		return event.Result(l.mouse(event, mouse, l.Select))
	}
	return l.keys.answer(event)
}

// keyAction is Do for a key. Once the list has been on screen, a key activates only
// an item the reader could see under the cursor.
func (l *rows[T]) keyAction(action keymap.Action) bool {
	if action == Activate && l.activate != nil && l.element.HasBeenAttached() {
		if _, ok := l.PresentedCurrent(); !ok {
			return true
		}
	}
	return l.Do(action)
}

// Do handles list actions and reports whether the action was accepted. Activate is
// accepted only when the list has an activation and an item under the cursor.
func (l *rows[T]) Do(action keymap.Action) bool {
	if action == Activate {
		return l.activateAt(l.Selected())
	}
	return l.navigate(action, l.Select)
}

func (l *rows[T]) activateAt(at int) bool {
	if l.activate == nil || at < 0 || at >= len(l.items) {
		return false
	}
	l.activate(at, l.items[at])
	return true
}

func (l *rows[T]) navigate(action keymap.Action, choose func(int)) bool {
	before := l.Selected()
	at, known := l.target(action, before)
	if !known {
		return false
	}
	choose(at)
	if at := l.Selected(); at == before && at >= 0 {
		// Explicit navigation requests visibility even at a boundary.
		l.scroll.publish(l.scroll.show(cursorTarget{}))
	}
	return true
}

func (l *rows[T]) target(action keymap.Action, from int) (int, bool) {
	page := max(l.presentation.Value().window-1, 1)
	var delta int
	switch action {
	case SelectPrev:
		delta = -1
	case SelectNext:
		delta = 1
	case SelectPageUp:
		delta = -page
	case SelectPageDown:
		delta = page
	case SelectFirst:
		return l.clampIndex(0), true
	case SelectLast:
		return l.clampIndex(len(l.items) - 1), true
	default:
		return 0, false
	}
	if len(l.items) == 0 {
		return 0, true
	}
	return moveIndex(from, delta, len(l.items), l.wrap), true
}

func (l *rows[T]) wheel(ev input.Mouse, shown listPresentation, choose func(int)) bool {
	if !ev.Pos.In(shown.visible) {
		return false
	}
	l.pointer.Left()
	if l.followSelection {
		choose(moveIndex(l.selected, l.scroll.wheel.Accumulate(ev), len(l.items), l.wrap))
		return true
	}
	return l.scroll.HandleWheel(ev)
}

// mouse settles ev, the event's report in the coordinates of the staged rows, against
// the rows the reader pointed at.
func (l *rows[T]) mouse(event scene.Event, ev input.Mouse, choose func(int)) bool {
	if l.interactive != nil {
		// Row targets show the pointer, so every report can change what they paint.
		defer l.element.Invalidate()
	}
	shown, _ := event.Read(&l.presentation)
	switch ev.Action {
	case input.WheelUp, input.WheelDown:
		return l.wheel(ev, shown, choose)
	case input.MouseDown:
		return l.press(event, ev, shown, choose)
	case input.MouseDrag:
		return l.drag(event, ev, shown, choose)
	case input.MouseUp:
		return l.release(event, ev, shown)
	default:
		return l.pointer.handle(event, ev) && l.interactive != nil
	}
}

// press moves the cursor to the row a left press landed on.
func (l *rows[T]) press(event scene.Event, ev input.Mouse, shown listPresentation, choose func(int)) bool {
	l.pointer.Left()
	at, hit := shown.hit(ev.Pos, l.contentRevision)
	if ev.Button != input.ButtonLeft || !hit || !l.pointer.handle(event, ev) {
		return false
	}
	l.pressedRow, l.pressedAction = at, shown.actionAt(at, ev.Pos)
	choose(at)
	return true
}

// drag moves the cursor with a press still held. Reaching another row or target takes
// back the activation that press began.
func (l *rows[T]) drag(event scene.Event, ev input.Mouse, shown listPresentation, choose func(int)) bool {
	if !l.pointer.handle(event, ev) {
		return false
	}
	at, hit := shown.hit(ev.Pos, l.contentRevision)
	if !hit || at != l.pressedRow || shown.actionAt(at, ev.Pos) != l.pressedAction {
		l.pressedRow = -1
	}
	if hit {
		choose(at)
	}
	return hit
}

// release settles a left press, activating the row it began and ended on.
func (l *rows[T]) release(event scene.Event, ev input.Mouse, shown listPresentation) bool {
	if !l.pointer.handle(event, ev) {
		return false
	}
	if l.pointer.Clicked(input.ButtonLeft) {
		at, hit := shown.hit(ev.Pos, l.contentRevision)
		if !hit || at != l.pressedRow || shown.actionAt(at, ev.Pos) != l.pressedAction {
			return true
		}
		if l.pressedAction == "" {
			l.activateAt(at)
		} else if l.onAction != nil {
			l.onAction(at, l.items[at], l.pressedAction)
		}
	}
	return true
}

func (l *rows[T]) HeightForWidth(int) int { return len(l.items) }

// Losing focus cancels an unfinished gesture or key sequence.
func (l *rows[T]) focusChanged(has bool) {
	if !has {
		l.pointer.Left()
		l.keys.reset(nil)
	}
}

func (l *rows[T]) Scroll() *Scroll { return &l.scroll }

func (l *rows[T]) Draw(v scene.Frame) {
	l.DrawRows(v, l.rowPainter)
}

// DrawRows paints visible items with a frame-local renderer while List retains
// selection, scrolling and pointer routing. Callbacks must be observationally pure.
// It panics unless the list is mounted in the frame's scene outside read-only projection.
func (l *rows[T]) DrawRows(v scene.Frame, draw func(grid.View, int, T, bool)) {
	requireProjection(l.element, v)
	width, height := v.Size()
	total := len(l.items)
	scroll := l.scroll.Stage(v, total, height)
	selected := l.Selected()
	if l.followSelection && selected >= 0 {
		scroll.Reveal(selected, selected)
	}
	first := scroll.Offset()
	visible := v.Visible()
	p := listPresentation{selected: selected, visible: visible, window: height, first: first, total: total, contentRevision: l.contentRevision}
	if l.interactive != nil && draw == nil {
		p.targets = make(map[int][]RowTarget)
	}
	defer func() { l.presentation.Stage(v, p) }()
	l.pointer.Stage(v, v.Bounds())
	if draw == nil && l.interactive == nil || visible.Empty() {
		return
	}
	end := min(visible.Max.Y, total-first)
	for y := visible.Min.Y; y < end; y++ {
		index := first + y
		row := v.Sub(grid.Area(0, y, width, 1)).View
		if draw != nil {
			draw(row, index, l.items[index], index == selected)
			continue
		}
		state := l.rowState(index, index == selected)
		targets := l.interactive(row, index, l.items[index], state)
		if len(targets) > 0 {
			p.targets[index] = slices.Clone(targets)
		}
	}
}

func (l *rows[T]) placeTarget(target any, from scrollGeometry) scrollGeometry {
	if target != (cursorTarget{}) {
		return placeRows(target, from)
	}
	from.layout(len(l.items), from.window)
	from.revealRange(l.selected, l.selected)
	return from
}

func (l *rows[T]) rowState(index int, selected bool) RowState {
	s := RowState{Selected: selected}
	if pos, inside := l.pointer.Position(); inside {
		shown := l.presentation.Value()
		if at, hit := shown.hit(pos, l.contentRevision); hit && at == index {
			s.Hovered = true
			s.HoverAction = shown.actionAt(index, pos)
		}
	}
	if l.pointer.Pressing() && l.pressedRow == index {
		s.Pressed = true
		s.PressAction = l.pressedAction
	}
	return s
}

type listPresentation struct {
	targets                        map[int][]RowTarget
	contentRevision                uint64
	visible                        image.Rectangle
	window, first, total, selected int
}

// hit is the item at point in this frame, unless the items have been replaced since.
func (p listPresentation) hit(point image.Point, revision uint64) (int, bool) {
	at := p.first + point.Y
	if p.contentRevision != revision || !point.In(p.visible) || at >= p.total {
		return 0, false
	}
	return at, true
}

func (p listPresentation) actionAt(at int, point image.Point) keymap.Action {
	for _, target := range slices.Backward(p.targets[at]) {
		if image.Pt(point.X, 0).In(target.Area) {
			return target.Action
		}
	}
	return ""
}

func (l *rows[T]) clampIndex(i int) int {
	if len(l.items) == 0 {
		return 0
	}
	return min(max(i, 0), len(l.items)-1)
}

// Subscribe observes completed collection or selection changes on the UI owner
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

func (l *rows[T]) Row() func(grid.View, int, T, bool) { return l.rowPainter }

func (l *rows[T]) SetRow(value func(grid.View, int, T, bool)) {
	requireMutable(l.element)
	l.interactive = nil
	setting.Replace(l.element, &l.rowPainter, value)
}

func (l *rows[T]) Wrap() bool { return l.wrap }

func (l *rows[T]) SetWrap(value bool) {
	setting.Assign(l.element, &l.wrap, value)
}

func (l *rows[T]) contentVersion() scene.ContentVersion {
	return scene.ContentVersion{Revision: l.contentRevision}
}
