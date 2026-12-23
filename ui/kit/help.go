package kit

import (
	"cmp"
	"iter"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// KeyBindings returns the keys of an action, as [base.Bindings] and [keymap.Map] do.
type KeyBindings interface {
	Keys(action keymap.Action) []input.Keys
}

// KeySources are several [KeyBindings] in the order in which a key reaches them. The first
// one that binds an action counts.
type KeySources []KeyBindings

func (s KeySources) Keys(action keymap.Action) []input.Keys {
	for _, source := range s {
		if keys := source.Keys(action); len(keys) != 0 {
			return keys
		}
	}
	return nil
}

// Help is a row of key hints, read from the key bindings themselves. An action without a
// key is left out.
type Help struct {
	Theme Theme
	// Keys are the Bindings of the control that handles the keys, or [KeySources] for
	// several.
	Keys KeyBindings
	// Show lists the actions, the most important first. Their names are shown as words.
	Show []keymap.Action
	// Separator is put between hints. If it is empty, two spaces are.
	Separator string
}

// HeightForWidth returns zero if none of the actions has a key.
func (h Help) HeightForWidth(int) int {
	for range h.hints() {
		return 1
	}
	return 0
}

func (h Help) drawFooter(view grid.View) {
	width, height := view.Size()
	if height > 0 {
		h.Draw(view.Sub(grid.Area(0, height-1, width, 1)))
	}
}

func (h Help) hints() iter.Seq2[keymap.Action, input.Keys] {
	return func(yield func(keymap.Action, input.Keys) bool) {
		if h.Keys == nil {
			return
		}
		for _, action := range h.Show {
			bound := h.Keys.Keys(action)
			if len(bound) > 0 && !yield(action, bound[0]) {
				return
			}
		}
	}
}

// Draw draws the hints that fit, in order. A hint is never cut.
func (h Help) Draw(v grid.View) {
	line := Hints{Theme: h.Theme, Separator: h.Separator}
	for action, binding := range h.hints() {
		line.Add(binding.String(), actionLabel(action))
	}
	line.Draw(v)
}

// Hints is a row of keys with labels, the most important first.
type Hints struct {
	Theme     Theme
	Separator string
	items     []hint
}

type hint struct{ key, label string }

// Add ignores an empty key.
func (h *Hints) Add(key, label string) {
	if key != "" {
		h.items = append(h.items, hint{key: key, label: label})
	}
}

// Draw draws the pairs that fit. A pair is never cut.
func (h *Hints) Draw(v grid.View) {
	w, height := v.Size()
	if w <= 0 || height <= 0 {
		return
	}
	separator := cmp.Or(h.Separator, "  ")
	gap := text.Of(separator, h.Theme.Subtle)

	x := 0
	for _, item := range h.items {
		key := text.Of(item.key, h.Theme.Accent)
		does := text.Of(item.label, h.Theme.Muted)
		need := layout.Sum(key.Width(), 1, does.Width())
		if x > 0 {
			need = layout.Sum(need, gap.Width())
		}
		if layout.Sum(x, need) > w {
			return
		}
		if x > 0 {
			x = layout.Sum(x, gap.Draw(v, x, 0))
		}
		x = layout.Sum(x, key.Draw(v, x, 0))
		x = layout.Sum(x, v.Text(x, 0, " ", h.Theme.Muted))
		x = layout.Sum(x, does.Draw(v, x, 0))
	}
}

func actionLabel(action keymap.Action) string {
	return strings.ReplaceAll(action.String(), "-", " ")
}
