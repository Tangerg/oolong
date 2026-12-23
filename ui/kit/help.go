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

// KeyBindings is what a hint needs to know about keys. A control's
// [base.Bindings] and a plain *keymap.Map both satisfy it.
type KeyBindings interface {
	Keys(action keymap.Action) []input.Keys
}

// KeySources reads the keys of several controls as one, so that a row can name an
// editor's own keys beside those of the [base.Shortcuts] around it. The first source
// that binds an action answers for it: list them in the order a key reaches them.
type KeySources []KeyBindings

func (s KeySources) Keys(action keymap.Action) []input.Keys {
	for _, source := range s {
		if keys := source.Keys(action); len(keys) != 0 {
			return keys
		}
	}
	return nil
}

// Help is a row of key hints.
//
// The keystrokes come from what handles them, so a hint cannot disagree with what the
// key does: there is one place a key is bound, and this asks it.
// An action with nothing bound to it is not shown, because a hint nobody can press is
// worse than no hint.
type Help struct {
	Theme Theme
	// Keys is read for the chords bound to each shown action. Pass the Bindings of the
	// control that answers them, or [KeySources] when several do.
	Keys KeyBindings
	// Show are the actions to show, in the order they matter. Hiding one is leaving it
	// out: an action that works and that nobody needs told about is simply not listed.
	//
	// Each identifier is shown as words by this appearance layer; the key map carries
	// only identity and binding policy.
	Show []keymap.Action
	// Separator sits between hints. Empty uses two spaces, which separates without
	// adding another thing to look at.
	Separator string
}

// HeightForWidth returns one row when a requested action has a binding, otherwise zero.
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

// Draw writes as many hints as fit, in order, dropping the rest.
//
// Dropping rather than truncating the last one: half a hint is not a hint, and the
// bindings are listed in the order they matter so the ones that survive a narrow
// terminal are the ones worth keeping.
func (h Help) Draw(v grid.View) {
	line := Hints{Theme: h.Theme, Separator: h.Separator}
	for action, binding := range h.hints() {
		line.Add(binding.String(), actionLabel(action))
	}
	line.Draw(v)
}

// Hints holds context-specific key labels in display priority order.
type Hints struct {
	Theme     Theme
	Separator string
	items     []hint
}

type hint struct{ key, label string }

// Add omits an unbound key.
func (h *Hints) Add(key, label string) {
	if key != "" {
		h.items = append(h.items, hint{key: key, label: label})
	}
}

// Draw fits whole key and label pairs into one row.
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

// actionLabel is presentation policy: action identifiers use hyphens, while this
// appearance renders them as words. It deliberately does not live in keymap.
func actionLabel(action keymap.Action) string {
	return strings.ReplaceAll(action.String(), "-", " ")
}
