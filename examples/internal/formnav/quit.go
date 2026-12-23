// Package formnav has the keys that leave an example with a form.
package formnav

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Quit handles Escape and Ctrl+C after the form, so that the form can first cancel a
// submission.
func Quit(content scene.Element, quit func()) scene.Element {
	const exit keymap.Action = "quit"
	keys := &keymap.Map{}
	keys.Bind(exit, input.Chord{Code: input.Esc})
	keys.Bind(exit, input.Ctrl.Rune('c'))
	return base.NewShortcuts(base.ShortcutsConfig{Content: content, Keys: keys, Do: func(keymap.Action) bool {
		quit()
		return true
	}}).Element()
}
