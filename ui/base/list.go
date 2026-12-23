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
// visible; Row supplies appearance. The zero value is ready. A List must not be
// copied after first use.
type List[T any] struct {
	rows[T]
}

// A promoted method would fault on the embedded field before checking its owner.
func (l *List[T]) requiredRows() *rows[T] {
	if l == nil {
		panic("base: nil list")
	}
	return &l.rows
}

// Len returns the item count. It panics on a nil List.
func (l *List[T]) Len() int { return l.requiredRows().Len() }

// At returns the item and whether index is in bounds. It panics on a nil List
// even when index is negative.
func (l *List[T]) At(index int) (T, bool) { return l.requiredRows().At(index) }

// rows is what every list-shaped controller shares: owned items, the cursor,
// scrolling, pointer routing and navigation keys. It has no element of its own;
// the controller that embeds it supplies the one identity its scene sees, so no
// collaborator can construct a second identity for the same rows. A controller
// with its own replacement policy, such as Table's sort, shadows SetItems.
type rows[T any] struct {
	changes  subscriptions[struct{}]
	element  scene.Element
	geometry eventGeometry

	// items are private so replacing them cannot bypass selection clamping or leave
	// committed routing totals describing a collection the list no longer owns.
	items []T
	// Indices distinguish equal items for row appearance. Callbacks run during drawing
	// and must be observationally pure.
	rowPainter func(v grid.View, at int, item T, selected bool)
	// Nil uses [DefaultListKeys].
	keys keyBinding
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

	// Cursor movement revokes delayed row actions without changing row addresses.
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
	Keys            *keymap.Map
	Wrap            bool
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
	l.configure(config, l.Element)
	l.SetItems(config.Items)
	return l
}

// configure installs construction settings before the rows have an identity.
func (l *rows[T]) configure(config ListConfig[T], owner func() scene.Element) {
	l.rowPainter, l.keys.current, l.wrap = config.Row, config.Keys, config.Wrap
	if config.InteractiveRow != nil && config.Row != nil {
		panic("base: list has two row painters")
	}
	l.interactive, l.onAction, l.followSelection = config.InteractiveRow, config.Action, config.FollowSelection
	l.activate = config.Activate
	if same := config.Same; same != nil {
		l.indexOf = func(current T, items []T) int {
			return readProjection(owner(), func() int {
				return slices.IndexFunc(items, func(item T) bool { return same(current, item) })
			})
		}
	}
}

// adopt makes element the identity these rows mutate, scroll and bind keys under.
func (l *rows[T]) adopt(element scene.Element) {
	l.element = element
	l.scroll.element, l.scroll.place = element, l.placeTarget
	l.keys.attach(element)
}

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
	l.keys.Reset(func() {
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
	presented := l.geometry.read(&l.presentation)
	if presented.contentRevision != l.contentRevision || !point.In(presented.visible) {
		return 0, false
	}
	at := presented.first + point.Y
	if at >= presented.total {
		return 0, false
	}
	return at, true
}

// Handle answers keys, the wheel and a press, reporting whether it consumed the event.
func (l *rows[T]) Handle(ev input.Event) bool {
	requireMutable(l.element)
	if mouse, ok := ev.(input.Mouse); ok {
		return l.mouse(mouse, l.Select)
	}
	return l.handleKey(ev, listKeys, func(action keymap.Action) bool {
		if action == Activate && l.activate != nil && l.element.HasBeenAttached() {
			if _, ok := l.PresentedCurrent(); !ok {
				return true
			}
		}
		return l.Do(action)
	})
}

func (l *rows[T]) handleKey(ev input.Event, defaults func() *keymap.Map, do func(keymap.Action) bool) bool {
	return l.keys.handle(ev, &l.element, defaults, do)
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
	page := max(l.geometry.read(&l.presentation).window-1, 1)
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

func (l *rows[T]) actionAt(at int, pos image.Point) keymap.Action {
	p := l.geometry.read(&l.presentation)
	if targets, ok := p.targets[at]; ok {
		for _, target := range slices.Backward(targets) {
			if image.Pt(pos.X, 0).In(target.Area) {
				return target.Action
			}
		}
	}
	return ""
}

func (l *rows[T]) wheel(ev input.Mouse, choose func(int)) bool {
	if !ev.Pos.In(l.geometry.read(&l.presentation).visible) {
		return false
	}
	l.pointer.Left()
	if l.followSelection {
		choose(moveIndex(l.selected, l.scroll.wheel.Accumulate(ev), len(l.items), l.wrap))
		return true
	}
	return l.scroll.HandleWheel(ev)
}

func (l *rows[T]) mouse(ev input.Mouse, choose func(int)) bool {
	if l.interactive != nil {
		defer l.element.Invalidate()
		if ev.Action == input.MouseLeave || ev.Action == input.MouseMove {
			return l.pointer.Handle(ev)
		}
	}
	return l.routeMouse(ev, choose)
}

func (l *rows[T]) routeMouse(ev input.Mouse, choose func(int)) bool {
	switch ev.Action {
	case input.MouseCancel:
		l.pointer.Left()
		return false
	case input.WheelUp, input.WheelDown:
		return l.wheel(ev, choose)
	case input.MouseDown:
		l.pointer.Left()
		if ev.Button != input.ButtonLeft {
			return false
		}
		at, hit := l.Hit(ev.Pos)
		if !hit {
			return false
		}
		l.pressedRow = at
		l.pressedAction = l.actionAt(at, ev.Pos)
	case input.MouseDrag:
		if !ev.Drags(input.ButtonLeft) {
			return false
		}
		if at, hit := l.Hit(ev.Pos); !hit || at != l.pressedRow || l.actionAt(at, ev.Pos) != l.pressedAction {
			l.pressedRow = -1
		}
	case input.MouseUp:
		return l.release(ev)
	default:
		return false
	}
	if !l.pointer.Handle(ev) {
		return false
	}
	at, ok := l.Hit(ev.Pos)
	if !ok {
		return false
	}
	choose(at)
	return true
}

// release settles a left press, activating the row it began and ended on.
func (l *rows[T]) release(ev input.Mouse) bool {
	if !l.pointer.Handle(ev) {
		return false
	}
	if l.pointer.Clicked(input.ButtonLeft) {
		at, hit := l.Hit(ev.Pos)
		if !hit || at != l.pressedRow || l.actionAt(at, ev.Pos) != l.pressedAction {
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
		l.keys.Clear()
	}
}

func (l *rows[T]) Focused() bool { return l.element.Focused() }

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
		if at, hit := l.Hit(pos); hit && at == index {
			s.Hovered = true
			s.HoverAction = l.actionAt(index, pos)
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

func (l *rows[T]) Keys() *keymap.Map { return l.keys.current }

// KeysFor is what the effective key map binds to action, defaults included.
func (l *rows[T]) KeysFor(action keymap.Action) []input.Keys { return l.keys.bound(listKeys, action) }

func (l *rows[T]) SetKeys(keys *keymap.Map) {
	l.keys.set(l.element, keys)
}

func (l *rows[T]) contentVersion() scene.ContentVersion {
	return scene.ContentVersion{Revision: l.contentRevision}
}

func (l *List[T]) Element() scene.Element {
	if l.element.IsZero() {
		l.element = scene.NewElement(scene.ElementConfig{
			Measure: layout.MeasureRows(l.HeightForWidth), Paint: l.Draw,
			Handle: func(e scene.Event) scene.EventResult { return partEvent(e, l.Handle, &l.geometry, &l.pointer.geometry) }, Focusable: func() bool { return true }, FocusChanged: l.focusChanged,
			Content: l.contentVersion,
			Semantics: func() scene.Semantic {
				return scene.Semantic{Role: scene.RoleList, Value: strconv.Itoa(l.Selected())}
			}, Actions: append(collectionActions(&l.rows, unchangedItem[T]), collectionActivateAction(&l.rows)),
		})
		l.adopt(l.element)
	}
	return l.element
}
