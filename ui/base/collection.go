package base

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// RowsConfig describes the items of a [List] or a [Tree].
type RowsConfig[T any] struct {
	// Items are copied, but not the data they point to.
	Items []T
	// Key identifies an item, so that the cursor, open branches and a click follow it when
	// the items are replaced. An item with an empty key is known by its position, and a
	// replacement ends a click on it. Two items with the same key panic. Key also runs while
	// a frame is prepared and must be pure.
	Key func(item T) string
	// Text is what the default row shows, what a pattern matches and what automation reads.
	// Nil means empty text. It runs while a frame is prepared and must be pure.
	Text func(item T) string
	// Row draws one row. Nil draws its text.
	Row RowPainter[T]
	// Look may be nil, which uses the zero [Look].
	Look LookSource
	// Act runs an action on an item: [Activate] for a click or its key, and every other
	// action of the key map that the control does not use itself. A key acts only on an item
	// that was visible under the cursor.
	//
	// Act returns what took effect, even with an error. [scene.ErrUnavailable] without an
	// effect leaves the key to the surrounding control. Any other error is shown below the
	// rows until the next action.
	Act func(ctx context.Context, item T, action keymap.Action) (scene.ActionState, error)
	// Actions are the actions besides [Activate] that automation can request.
	Actions []RowAction
	// Keys may be nil, which uses the control's defaults.
	Keys *keymap.Map
	// MaxRows limits the height the control asks for. Zero means no limit.
	MaxRows int
	// Wrap moves the cursor from either end to the other.
	Wrap bool
	// FollowSelection keeps the cursor visible after a resize and makes the wheel move it
	// instead of scrolling.
	FollowSelection bool
}

// RowAction describes an action of [RowsConfig] Act for automation.
type RowAction struct {
	ID     scene.ActionID
	Label  string
	Action keymap.Action
}

type collection[T any] struct {
	rows[T, string]
	act func(context.Context, T, keymap.Action) (scene.ActionState, error)
	// own handles the actions that the control uses itself. Act gets the rest.
	own func(row int, action keymap.Action) bool
}

func (c *collection[T]) configure(config RowsConfig[T], policy rowsPolicy[T, string]) {
	c.act, c.own = config.Act, policy.handle
	if key := config.Key; key != nil {
		policy.key = func(item T) (string, bool) { name := key(item); return name, name != "" }
	}
	policy.handle = func(row int, action keymap.Action) bool {
		return c.owns(row, action) || c.act != nil && c.perform(row, action)
	}
	policy.click = Activate
	c.rows.configure(config, policy)
}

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

// Revision changes when the cursor moves to another item and when the items or their
// rows are replaced.
func (c *collection[T]) Revision() uint64 { return c.revision + c.contentRevision }

func (c *collection[T]) owns(row int, action keymap.Action) bool {
	return c.own != nil && c.own(row, action)
}

// keyAction uses a key up if the item it was meant for is no longer visible under the
// cursor.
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

func (c *collection[T]) perform(row int, action keymap.Action) bool {
	return c.feedback.run(c.element, func() (scene.ActionState, error) {
		return c.request(context.Background(), row, action)
	})
}

// Request runs [RowsConfig] Act on a row and returns the result. It does not move the
// cursor or show an error below the rows. A row that does not exist returns
// [scene.ErrUnavailable]. For a row observed earlier use the element's actions, which
// fail once the rows have changed.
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

// successors maps the position of an item to its position in items, or to -1. An item
// without a key matches one without a key at the same position. Items that share a key
// panic here, before anything changes.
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
		key, ok := c.key(item)
		if !ok {
			continue
		}
		if _, taken := places[key]; taken {
			panic(fmt.Sprintf("base: two items have the key %q", key))
		}
		places[key] = at
	}
	return func(at int) int {
		if key, ok := c.key(c.items[at]); ok {
			if next, found := places[key]; found {
				return next
			}
			return -1
		}
		if at < len(items) {
			if _, ok := c.key(items[at]); !ok {
				return at
			}
		}
		return -1
	}
}
