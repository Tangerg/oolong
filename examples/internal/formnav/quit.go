// Package formnav handles navigation that a form leaves to its example.
package formnav

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Quit answers Escape and Ctrl+C around content. The form inside is asked first, so it
// can cancel a pending submission.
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
