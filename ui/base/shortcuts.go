package base

import (
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

type ShortcutsConfig struct {
	// Content is where the keys work. A key typed outside it does not reach the shortcuts.
	Content scene.Element
	// Keys may be nil, which binds nothing.
	Keys *keymap.Map
	// Do runs an action and reports whether it used the key, which otherwise goes on as if
	// it were not bound. [FocusNext] and [FocusPrev] move the focus instead. Nil declines
	// every other action.
	Do func(keymap.Action) bool
	// First asks the shortcuts before the content, even while a modal layer in it has the
	// keyboard, for example to quit from anywhere. Otherwise they get only the keys that
	// the content does not use.
	First bool
}

// Shortcuts binds actions of the application to keys around some content, separately from
// the keys of the controls in it. They nest: with First the outermost is asked first,
// otherwise the innermost. Create it with [NewShortcuts].
type Shortcuts struct {
	keys  *Bindings
	group *scene.Group
}

// NewShortcuts panics for content that is empty or mounted elsewhere.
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

// Bindings binds nothing until a map is set.
func (s *Shortcuts) Bindings() *Bindings { return s.keys }

func (s *Shortcuts) resume(event scene.Event) scene.EventResult { return s.keys.resume(event) }

func (s *Shortcuts) answer(event scene.Event) scene.EventResult { return s.keys.Answer(event) }

func noKeys() *keymap.Map { return nil }
