// Package formnav handles navigation that bubbles past an example's form.
package formnav

import (
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Quit handles Escape and Ctrl+C on the enclosing group. The focused form gets
// first refusal so it can cancel a pending submission.
func Quit(quit func()) func(scene.Event) scene.EventResult {
	const exit keymap.Action = "quit"
	var keys keymap.Map
	keys.Bind(exit, input.Chord{Code: input.Esc})
	keys.Bind(exit, input.Ctrl.Rune('c'))
	return func(event scene.Event) scene.EventResult {
		key, ok := event.Input().(input.Key)
		if !ok {
			return scene.EventResult{}
		}
		if _, bound := keys.ActionFor(key); bound {
			quit()
			return scene.EventResult{Consumed: true}
		}
		return scene.EventResult{}
	}
}
