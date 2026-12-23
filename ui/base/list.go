package base

import (
	"context"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// List shows one item to a row and owns the cursor, scrolling and what narrows and
// orders the rows. The items keep the caller's order throughout: a pattern shows the
// ones it matches, best first, and a sort orders those by a column, so clearing either
// brings back what was there before it. Moving the cursor keeps it visible.
// Construct it with [NewList]. A List must not be copied after first use.
type List[T any] struct {
	collection[T]
	arrangement
	sortColumns []func(a, b T) int
	// awaiting is set by a [Picker], whose query then owns the pattern. It reports
	// whether what matches the query is still being looked up.
	awaiting func() bool
}

// arrangement decides which items have a row and in what order.
type arrangement struct {
	matcher *fuzzy.Matcher
	sort    *SortOrder
}

type SortOrder struct {
	Column     int
	Descending bool
}

type ListConfig[T any] struct {
	RowsConfig[T]
	// SortColumns compares items by each column the rows can be sorted by. A nil entry
	// is a column with no order of its own. Comparisons must be pure strict weak
	// orderings; items one finds equal keep the order they would have without it. Any
	// column, even one without an order, makes the list a table to assistive clients.
	SortColumns []func(a, b T) int
}

const (
	ActionSort      scene.ActionID = "sort"
	ActionClearSort scene.ActionID = "clear-sort"
)

// NewList panics for a negative MaxRows, or two items that share a key.
func NewList[T any](config ListConfig[T]) *List[T] {
	l := &List[T]{sortColumns: slices.Clone(config.SortColumns)}
	l.matcher = matching("")
	l.configure(config.RowsConfig, rowsPolicy[T]{describe: l.describeMatch, paint: paintLabel[T]})
	role := scene.RoleList
	var actions []scene.ActionBinding
	if config.Text != nil {
		actions = append(actions, l.patternAction())
	}
	if len(config.SortColumns) != 0 {
		role = scene.RoleTable
	}
	if slices.ContainsFunc(config.SortColumns, func(compare func(a, b T) int) bool { return compare != nil }) {
		actions = append(actions, l.sortAction(), l.clearSortAction())
	}
	l.present(config.RowsConfig, listKeys, func() scene.Semantic {
		semantic := scene.Semantic{Role: role, Name: l.Pattern()}
		if l.awaiting != nil && l.awaiting() {
			semantic.State = scene.StateBusy
		}
		return semantic
	}, actions...)
	l.SetItems(config.Items)
	return l
}

func (l *List[T]) describeMatch(_ int, row Row[T]) Row[T] {
	row.Match, _ = l.matcher.Score(row.Text)
	return row
}

// SetItems replaces the items under the pattern and sort in force. The cursor stays on
// its item wherever that moved, and on its row when the item is gone. The slice is
// copied. A panic from a callback, or for two items that share a key, leaves the list
// as it was.
func (l *List[T]) SetItems(items []T) {
	requireMutable(l.element)
	var order []int
	var cursor int
	l.element.ReadOnly(func() {
		successor := l.successors(items)
		order = l.arrange(l.arrangement, items)
		cursor = l.follow(order, successor)
	})
	l.publish(func() ([]int, int) {
		l.items = own(l.items, items)
		return order, cursor
	})
}

// Reset starts over with other items and another pattern, on the first row. Observers
// never see the new pattern applied to the old items. It panics as SetItems and
// SetPattern do.
func (l *List[T]) Reset(pattern string, items []T) {
	l.requireOwnPattern()
	l.restart(pattern, items)
}

func (l *List[T]) restart(pattern string, items []T) {
	requireMutable(l.element)
	next := arrangement{matcher: matching(pattern), sort: l.sort}
	var order []int
	l.element.ReadOnly(func() {
		l.successors(items)
		order = l.arrange(next, items)
	})
	l.publish(func() ([]int, int) {
		l.items, l.arrangement = own(l.items, items), next
		l.scroll.toTop()
		return order, 0
	})
}

// Pattern is what the rows are narrowed by. Empty shows every item.
func (l *List[T]) Pattern() string { return l.matcher.Pattern() }

// SetPattern shows the items whose text the pattern matches, best first, with the
// cursor on the first of them. The cursor does not stay where it was: after a
// keystroke the rows under it are other rows, and staying on the third one is how a
// reader picks something they did not mean. It panics in a [Picker], where the pattern
// follows the query.
func (l *List[T]) SetPattern(pattern string) {
	l.requireOwnPattern()
	l.narrow(pattern)
}

func (l *List[T]) requireOwnPattern() {
	if l.awaiting != nil {
		panic("base: the pattern of a picker's list follows its query")
	}
}

func (l *List[T]) narrow(pattern string) {
	requireMutable(l.element)
	if pattern == l.Pattern() {
		return
	}
	next := arrangement{matcher: matching(pattern), sort: l.sort}
	order := readProjection(l.element, func() []int { return l.arrange(next, l.items) })
	l.publish(func() ([]int, int) {
		l.arrangement = next
		l.scroll.toTop()
		return order, 0
	})
}

// SortBy orders the rows by a column and reports whether the order changed. Repeating
// the current column reverses it.
func (l *List[T]) SortBy(column int) bool {
	order := SortOrder{Column: column}
	if l.sort != nil && l.sort.Column == column {
		order.Descending = !l.sort.Descending
	}
	return l.SetSort(order)
}

// SetSort orders the rows and reports whether that changed anything. The order applies
// to the items the list later receives as well. Asking for the current order again, or
// for a column that cannot be sorted by, does nothing.
func (l *List[T]) SetSort(order SortOrder) bool {
	requireMutable(l.element)
	if l.sort != nil && *l.sort == order || !l.sorts(order.Column) {
		return false
	}
	l.reorder(&order)
	return true
}

// ClearSort returns the rows to the order they have without a sort and reports whether
// they were sorted.
func (l *List[T]) ClearSort() bool {
	requireMutable(l.element)
	if l.sort == nil {
		return false
	}
	l.reorder(nil)
	return true
}

// Sorted returns the order in force and whether there is one.
func (l *List[T]) Sorted() (SortOrder, bool) {
	if l.sort == nil {
		return SortOrder{}, false
	}
	return *l.sort, true
}

func (l *List[T]) sorts(column int) bool {
	return column >= 0 && column < len(l.sortColumns) && l.sortColumns[column] != nil
}

// reorder keeps the cursor on its item, which keeps its place among the items.
func (l *List[T]) reorder(sort *SortOrder) {
	next := arrangement{matcher: l.matcher, sort: sort}
	order := readProjection(l.element, func() []int {
		if sort != nil && l.sort != nil && sort.Column == l.sort.Column {
			return l.turned()
		}
		return l.arrange(next, l.items)
	})
	cursor := l.follow(order, func(at int) int { return at })
	l.publish(func() ([]int, int) {
		l.arrangement = next
		return order, cursor
	})
}

// arrange is the order an arrangement gives items, or nil when every item keeps its
// own place.
func (l *List[T]) arrange(by arrangement, items []T) []int {
	var order []int
	if by.matcher.Pattern() != "" {
		order = by.matcher.Rank(items, l.text)
	}
	if by.sort == nil {
		return order
	}
	if order == nil {
		order = make([]int, len(items))
		for i := range order {
			order[i] = i
		}
	}
	compare := l.sortColumns[by.sort.Column]
	slices.SortStableFunc(order, func(a, b int) int {
		if by.sort.Descending {
			a, b = b, a
		}
		return compare(items[a], items[b])
	})
	return order
}

// turned is the order the rows are sorted in, the other way round. Items that compare
// equal are next to each other and keep their order.
func (l *List[T]) turned() []int {
	compare := l.sortColumns[l.sort.Column]
	order := make([]int, 0, len(l.order))
	for end := len(l.order); end > 0; {
		start := end - 1
		for start > 0 && compare(l.items[l.order[start-1]], l.items[l.order[start]]) == 0 {
			start--
		}
		order = append(order, l.order[start:end]...)
		end = start
	}
	return order
}

// follow is the row that order gives the successor of the item under the cursor, or
// the cursor's own row when the item has none.
func (l *List[T]) follow(order []int, successor func(at int) int) int {
	if l.Shown() == 0 {
		return l.cursor
	}
	row := successor(l.place(l.cursor))
	if order != nil && row >= 0 {
		row = slices.Index(order, row)
	}
	if row < 0 {
		return l.cursor
	}
	return row
}

func matching(pattern string) *fuzzy.Matcher {
	matcher := fuzzy.NewMatcher(strings.Clone(pattern))
	return &matcher
}

func (l *List[T]) patternAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[string, string]{
		ID: scene.ActionFill, Label: "Set filter pattern",
		Availability: func(string) scene.Availability {
			if l.awaiting != nil {
				return scene.Unavailable("the pattern follows a query")
			}
			return scene.Availability{}
		},
		Run: func(_ context.Context, pattern string) (scene.ActionResult[string], error) {
			before := l.contentRevision
			l.SetPattern(pattern)
			state := scene.AppliedIf(l.contentRevision != before)
			return scene.ActionResult[string]{State: state, Value: l.Pattern()}, nil
		},
	}).Binding()
}

func (l *List[T]) sortAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[SortOrder, *SortOrder]{
		ID: ActionSort, Label: "Set sort order",
		Availability: func(order SortOrder) scene.Availability {
			if !l.sorts(order.Column) {
				return scene.Unavailable("sort order is not available")
			}
			return scene.Availability{}
		},
		Run: func(_ context.Context, order SortOrder) (scene.ActionResult[*SortOrder], error) {
			state := scene.AppliedIf(l.SetSort(order))
			var current *SortOrder
			if order, sorted := l.Sorted(); sorted {
				current = &order
			}
			return scene.ActionResult[*SortOrder]{State: state, Value: current}, nil
		},
	}).Binding()
}

func (l *List[T]) clearSortAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[struct{}, struct{}]{
		ID: ActionClearSort, Label: "Clear sort order",
		Run: func(context.Context, struct{}) (scene.ActionResult[struct{}], error) {
			return scene.ActionResult[struct{}]{State: scene.AppliedIf(l.ClearSort())}, nil
		},
	}).Binding()
}
