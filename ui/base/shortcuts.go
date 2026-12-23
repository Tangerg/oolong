package base

import (
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// ShortcutsConfig binds an application's own actions to keys around Content.
type ShortcutsConfig struct {
	// Content is what the shortcuts cover. A key typed anywhere inside it reaches them,
	// and one typed beside it does not.
	Content scene.Element
	// Keys of nil binds nothing.
	Keys *keymap.Map
	// Do runs a bound action and reports whether it used the key. A key it declines goes
	// on as if nothing here bound it. [FocusNext] and [FocusPrev] move the focus and
	// never arrive here. Nil declines every other action.
	Do func(keymap.Action) bool
	// First asks the shortcuts before anything inside Content, and keeps them answering
	// while a modal layer inside Content holds the keyboard. It is for what must work
	// from anywhere, such as quitting, and for keys that Content would otherwise use
	// itself. Without it the content comes first, and a key arrives here when nothing
	// inside used it.
	First bool
}

// Shortcuts is the keyboard side of a composition: application actions bound around
// whatever they apply to. Its key map is separate from those of the controls inside, so
// a control's keys can be replaced without losing an application action, and either can
// use sequences of several keys.
//
// Shortcuts nest. Of several asked first, the outermost is asked first; of several
// asked after the content, the innermost is.
type Shortcuts struct {
	keys  *Bindings
	group *scene.Group
}

// NewShortcuts panics for content that is empty or already belongs to another scene
// relation.
func NewShortcuts(config ShortcutsConfig) *Shortcuts {
	s := &Shortcuts{}
	element := scene.ElementConfig{Shortcut: s.resume, Handle: s.answer}
	if config.First {
		element = scene.ElementConfig{Shortcut: s.answer}
	}
	s.group = scene.NewGroup(scene.GroupConfig{Overlay: true, Element: element, Items: []scene.Item{{Element: config.Content}}})
	do := config.Do
	if do == nil {
		do = func(keymap.Action) bool { return false }
	}
	s.keys = newBindings(bindingsConfig{element: s.group.Element(), keys: config.Keys, defaults: noKeys, do: do})
	return s
}

func (s *Shortcuts) Element() scene.Element { return s.group.Element() }

// Bindings reads an empty map until one is set.
func (s *Shortcuts) Bindings() *Bindings { return s.keys }

func (s *Shortcuts) resume(event scene.Event) scene.EventResult { return s.keys.resume(event) }

func (s *Shortcuts) answer(event scene.Event) scene.EventResult { return s.keys.Answer(event) }

// noKeys is the default map of a control that has no conventional keys. A nil map reads
// as empty.
func noKeys() *keymap.Map { return nil }
