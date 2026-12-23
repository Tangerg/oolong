package base

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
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
	// Look is what the rows are drawn with. Nil draws them with the zero [Look].
	Look LookSource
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
	// MaxRows is how many rows the control asks for at most. Zero asks for every one.
	MaxRows int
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

// collection is rows of items the application names and acts on.
type collection[T any] struct {
	rows[T]
	key func(T) string
	act func(context.Context, T, keymap.Action) (scene.ActionState, error)
	// own is the control's part of what an action on a row does. Act gets the rest.
	own func(row int, action keymap.Action) bool
}

func (c *collection[T]) configure(config RowsConfig[T], policy rowsPolicy[T]) {
	c.key, c.act, c.own = config.Key, config.Act, policy.handle
	policy.handle = func(row int, action keymap.Action) bool {
		return c.owns(row, action) || c.act != nil && c.perform(row, action)
	}
	policy.click = Activate
	c.rows.configure(config, policy)
}

// present builds the collection's element. The control supplies its semantics and
// further actions.
func (c *collection[T]) present(config RowsConfig[T], defaults func() *keymap.Map, semantics func() scene.Semantic, actions ...scene.ActionBinding) {
	c.rows.present(scene.ElementConfig{
		Semantics: func() scene.Semantic {
			semantic := semantics()
			semantic.Value = strconv.Itoa(c.Selected())
			return semantic
		},
		Actions: append(c.actions(config), actions...),
	}, bindingsConfig{keys: config.Keys, defaults: defaults, do: c.keyAction})
}

// Revision identifies the item under the cursor. It advances when the cursor moves to
// another one and whenever the items or their rows are replaced.
func (c *collection[T]) Revision() uint64 { return c.revision }

func (c *collection[T]) owns(row int, action keymap.Action) bool {
	return c.own != nil && c.own(row, action)
}

// keyAction is Do for a key. Once the control has been on screen, a key reaches Act
// only for an item the reader could see under the cursor, and is otherwise used up:
// they pressed it at something that is no longer there.
func (c *collection[T]) keyAction(action keymap.Action) bool {
	if c.navigate(action) || c.owns(c.Selected(), action) {
		return true
	}
	if c.act == nil {
		return false
	}
	if c.element.HasBeenAttached() {
		if _, seen := c.PresentedCurrent(); !seen {
			return true
		}
	}
	return c.perform(c.Selected(), action)
}

// perform runs Act for a reader, who is shown what went wrong.
func (c *collection[T]) perform(row int, action keymap.Action) bool {
	return c.feedback.run(c.element, func() (scene.ActionState, error) {
		return c.request(context.Background(), row, action)
	})
}

// Request runs [RowsConfig.Act] on a row and returns its outcome to the caller, without
// moving the cursor or showing an error below the rows. It returns
// [scene.ErrUnavailable] for a row that is not there. For a row observed earlier, use
// the element's semantic actions, which refuse it once the rows have changed.
func (c *collection[T]) Request(ctx context.Context, row int, action keymap.Action) (scene.ActionState, error) {
	requireMutable(c.element)
	state, err := c.request(ctx, row, action)
	if state != scene.Unchanged {
		c.element.Invalidate()
	}
	return state, err
}

func (c *collection[T]) request(ctx context.Context, row int, action keymap.Action) (scene.ActionState, error) {
	if err := context.Cause(ctx); err != nil {
		return scene.Unchanged, err
	}
	item, ok := c.At(row)
	if !ok || c.act == nil {
		return scene.Unchanged, scene.ErrUnavailable
	}
	state, err := c.act(ctx, item, action)
	if invalid := state.Validate(); invalid != nil {
		return scene.Unchanged, errors.Join(err, invalid)
	}
	return state, err
}

// successors finds the items of today in their replacement: it maps a place among the
// items to the place of the same item there, or to -1. An item without a key is
// whichever keyless one has its place. Two items sharing a key would leave a later
// lookup to chance, so they are refused before anything changes.
func (c *collection[T]) successors(items []T) func(at int) int {
	if c.key == nil {
		return func(at int) int {
			if at < len(items) {
				return at
			}
			return -1
		}
	}
	places := make(map[string]int, len(items))
	for at, item := range items {
		key := c.key(item)
		if _, taken := places[key]; taken && key != "" {
			panic(fmt.Sprintf("base: two items have the key %q", key))
		}
		places[key] = at
	}
	return func(at int) int {
		if key := c.key(c.items[at]); key != "" {
			if next, ok := places[key]; ok {
				return next
			}
			return -1
		}
		if at < len(items) && c.key(items[at]) == "" {
			return at
		}
		return -1
	}
}
