package base

import (
	"cmp"
	"context"

	"github.com/Tangerg/oolong/ui/core/scene"
)

const ActionReadItems scene.ActionID = "read-items"

// Refusal reasons shared by more than one collection operation.
const (
	staleCollectionRevision = "collection revision changed"
	unavailableValue        = "value is not available"
)

const (
	DefaultCollectionPageSize = 64
	MaxCollectionPageSize     = 256
)

// CollectionIndex names a row of the collection as it was observed. It carries a
// revision so a replaced, filtered or sorted row cannot silently inherit an action
// intended for the previous occupant of that position.
type CollectionIndex struct {
	ContentRevision uint64
	Index           int
}

// CollectionQuery pins the observed revision so pagination cannot mix collections.
// Zero Limit uses DefaultCollectionPageSize.
type CollectionQuery struct {
	ContentRevision uint64
	Start           int
	Limit           int
}

// CollectionPage is a run of the rows shown and what each of them says. References
// inside an item retain the application's ownership, as with [List.Items].
type CollectionPage[T any] struct {
	ContentRevision uint64
	Start           int
	Total           int
	Selected        int
	Rows            []Row[T]
}

type CollectionSelection[T any] struct {
	Address CollectionIndex
	Row     Row[T]
	Present bool
}

// actions are the ways automation reaches the rows. Acting on one exists only where
// the application supplied something to do.
func (c *collection[T]) actions(config RowsConfig[T]) []scene.ActionBinding {
	actions := []scene.ActionBinding{c.readAction(), c.selectAction()}
	if config.Act == nil {
		return actions
	}
	actions = append(actions, c.rowAction(RowAction{ID: scene.ActionActivate, Label: "Activate item", Action: Activate}))
	for _, action := range config.Actions {
		actions = append(actions, c.rowAction(action))
	}
	return actions
}

func (l *rows[T]) readAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[CollectionQuery, CollectionPage[T]]{
		ID: ActionReadItems, Label: "Read items",
		Availability: func(query CollectionQuery) scene.Availability {
			if query.ContentRevision != l.contentRevision {
				return scene.Unavailable(staleCollectionRevision)
			}
			if query.Start < 0 || query.Start > l.Shown() || query.Limit < 0 || query.Limit > MaxCollectionPageSize {
				return scene.Unavailable("item page is outside the collection budget")
			}
			return scene.Availability{}
		},
		Run: func(_ context.Context, query CollectionQuery) (scene.ActionResult[CollectionPage[T]], error) {
			page := CollectionPage[T]{ContentRevision: l.contentRevision, Start: query.Start, Total: l.Shown(), Selected: l.Selected()}
			limit := cmp.Or(query.Limit, DefaultCollectionPageSize)
			page.Rows = make([]Row[T], min(limit, l.Shown()-query.Start))
			l.element.ReadOnly(func() {
				for i := range page.Rows {
					page.Rows[i] = l.row(query.Start + i)
				}
			})
			return scene.ActionResult[CollectionPage[T]]{Value: page}, nil
		},
	}).Binding()
}

func (l *rows[T]) selectAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[CollectionIndex, CollectionSelection[T]]{
		ID: scene.ActionSelect, Label: "Select item", Availability: l.rowAvailability,
		Run: func(_ context.Context, address CollectionIndex) (scene.ActionResult[CollectionSelection[T]], error) {
			before := l.revision
			l.Select(address.Index)
			state := scene.AppliedIf(before != l.revision)
			selected := CollectionSelection[T]{Address: CollectionIndex{ContentRevision: l.contentRevision, Index: l.Selected()}}
			selected.Row, selected.Present = l.RowAt(l.Selected())
			return scene.ActionResult[CollectionSelection[T]]{State: state, Value: selected}, nil
		},
	}).Binding()
}

// rowAction lets automation act on an item the way a click does: the cursor moves to
// it first, so Act finds the item it is given under the cursor. The caller receives the
// error instead of the reader.
func (c *collection[T]) rowAction(offered RowAction) scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[CollectionIndex, struct{}]{
		ID: offered.ID, Label: offered.Label, Availability: c.rowAvailability,
		Run: func(ctx context.Context, address CollectionIndex) (scene.ActionResult[struct{}], error) {
			before := c.revision
			c.Select(address.Index)
			moved := scene.AppliedIf(before != c.revision)
			if address.ContentRevision != c.contentRevision {
				return scene.ActionResult[struct{}]{State: moved}, scene.ErrStale
			}
			state, err := c.Request(ctx, address.Index, offered.Action)
			return scene.ActionResult[struct{}]{State: max(state, moved)}, err
		},
	}).Binding()
}

func (l *rows[T]) rowAvailability(address CollectionIndex) scene.Availability {
	if address.ContentRevision != l.contentRevision {
		return scene.Unavailable(staleCollectionRevision)
	}
	if address.Index < 0 || address.Index >= l.Shown() {
		return scene.Unavailable("item is not available")
	}
	return scene.Availability{}
}
