package base

import (
	"context"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// List shows one item per row, with a cursor, a filter and a sort order. The items keep the
// caller's order: a pattern shows those that match, best first, and a sort reorders them,
// so clearing either brings the former rows back. Create it with [NewList]. A List must not
// be copied after first use.
type List[T any] struct {
	collection[T]
	arrangement
	sortColumns []func(a, b T) int
	// queried is set in a [Picker], where only the query changes the pattern.
	queried bool
	// awaiting is set if a Source finds the items, and nobody else may replace them then. It
	// reports whether they are still being looked up.
	awaiting func() bool
}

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
	// SortColumns compares two items by each column. Nil means that the column cannot be
	// sorted. A comparison must be pure and a strict weak ordering, and equal items keep
	// their order. With any column the list is a table for assistive clients.
	SortColumns []func(a, b T) int
}

const (
	ActionSort      scene.ActionID = "sort"
	ActionClearSort scene.ActionID = "clear-sort"
)

// NewList panics for a negative MaxRows and for two items with the same key.
func NewList[T any](config ListConfig[T]) *List[T] {
	l := &List[T]{sortColumns: slices.Clone(config.SortColumns)}
	l.matcher = matching("")
	l.configure(config.RowsConfig, rowsPolicy[T, string]{describe: l.describeMatch, paint: paintLabel[T]})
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

// SetItems replaces the items and keeps the pattern and the sort order. The cursor stays on
// its item, or on its row if the item is gone. It panics for two items with the same key, and
// in a [Picker] with a Source, where [Picker.Refresh] brings new items. After any panic the
// list is unchanged.
func (l *List[T]) SetItems(items []T) {
	if l.awaiting != nil {
		panic("base: the items of a picker's list come from its Source")
	}
	requireMutable(l.element)
	var order []int
	var cursor int
	l.element.ReadOnly(func() {
		successor := l.successors(items)
		order = l.arrange(l.arrangement, items)
		cursor = l.follow(order, successor)
	})
	l.publish(func() ([]int, int) {
		l.adopt(own(l.items, items))
		return order, cursor
	})
}

// Reset replaces the pattern and the items in one change and moves the cursor to the first
// row. It panics like [List.SetPattern] and [List.SetItems].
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
		l.adopt(own(l.items, items))
		l.arrangement = next
		l.scroll.toTop()
		return order, 0
	})
}

func (l *List[T]) Pattern() string { return l.matcher.Pattern() }

// SetPattern shows the items that match pattern fuzzily, best first, and moves the cursor
// to the first one. An empty pattern shows all items. It panics in a [Picker], whose query
// sets the pattern.
func (l *List[T]) SetPattern(pattern string) {
	l.requireOwnPattern()
	l.narrow(pattern)
}

func (l *List[T]) requireOwnPattern() {
	if l.queried {
		panic("base: the pattern of a picker's list follows its query")
	}
}

// narrow reports whether the pattern has changed.
func (l *List[T]) narrow(pattern string) bool {
	requireMutable(l.element)
	if pattern == l.Pattern() {
		return false
	}
	next := arrangement{matcher: matching(pattern), sort: l.sort}
	order := readProjection(l.element, func() []int { return l.arrange(next, l.items) })
	l.publish(func() ([]int, int) {
		l.arrangement = next
		l.scroll.toTop()
		return order, 0
	})
	return true
}

// SortBy sorts by column, or reverses the order if that is the sort column already. It
// reports whether the order has changed.
func (l *List[T]) SortBy(column int) bool {
	order := SortOrder{Column: column}
	if l.sort != nil && l.sort.Column == column {
		order.Descending = !l.sort.Descending
	}
	return l.SetSort(order)
}

// SetSort sorts the rows, now and after every change of the items, and reports whether the
// order has changed. A column without a comparison is ignored.
func (l *List[T]) SetSort(order SortOrder) bool {
	requireMutable(l.element)
	if l.sort != nil && *l.sort == order || !l.sorts(order.Column) {
		return false
	}
	l.reorder(&order)
	return true
}

// ClearSort reports whether the list was sorted.
func (l *List[T]) ClearSort() bool {
	requireMutable(l.element)
	if l.sort == nil {
		return false
	}
	l.reorder(nil)
	return true
}

func (l *List[T]) Sorted() (SortOrder, bool) {
	if l.sort == nil {
		return SortOrder{}, false
	}
	return *l.sort, true
}

func (l *List[T]) sorts(column int) bool {
	return column >= 0 && column < len(l.sortColumns) && l.sortColumns[column] != nil
}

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

// arrange returns nil if every item keeps its place.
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

// turned returns the rows in reverse, except that equal items, which are next to each
// other, keep their order.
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

// follow returns the row that order gives to the item under the cursor, or the current row
// if the item is gone.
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
			if l.queried {
				return scene.Unavailable("the pattern follows a query")
			}
			return scene.Availability{}
		},
		Run: func(_ context.Context, pattern string) (scene.ActionResult[string], error) {
			state := scene.AppliedIf(l.narrow(pattern))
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
