package base

import (
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
)

func (e *Editor) handleEvent(event scene.Event) scene.EventResult {
	switch in := event.Input().(type) {
	case input.Paste:
		e.Insert(in.Text)
		return event.Result(true)
	case input.Mouse:
		return event.Result(e.handleMouse(event, in))
	default:
		return e.keys.answer(event)
	}
}

func (e *Editor) Do(action keymap.Action) bool {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	for _, movement := range editorMovements {
		switch action {
		case movement.extend:
			e.Anchor()
			movement.run(e)
			return true
		case movement.move:
			movement.run(e)
			e.SelectNone()
			return true
		}
	}
	do, ok := editorActions[action]
	if !ok {
		return false
	}
	do(e)
	return true
}

func (e *Editor) typed(key input.Key) bool {
	typed := key.Typed()
	if typed == "" {
		return false
	}
	e.insert(text.Printable(typed), coalesceEdit)
	return true
}

// Losing the keyboard ends transient input. Cursor painting reads scene focus directly.
func (e *Editor) focusChanged(has bool) {
	if !has {
		e.endTyping()
		e.keys.reset(nil)
	}
	e.updates.changes.publish(struct{}{}, func() {})
}

var editorActions = map[keymap.Action]func(*Editor){
	DeleteBack: func(e *Editor) {
		if !e.DeleteSelection() {
			e.DeleteBack()
		}
	},
	DeleteForward: func(e *Editor) {
		if !e.DeleteSelection() {
			e.DeleteForward()
		}
	},
	DeleteWordBack: (*Editor).DeleteWordBack,
	KillToEnd:      (*Editor).KillToEnd,
	KillToStart:    (*Editor).KillToStart,
	Yank:           (*Editor).Yank,
	YankPop:        (*Editor).YankPop,
	InsertNewline:  (*Editor).Newline,
	Undo:           (*Editor).Undo,
	Redo:           (*Editor).Redo,
	SelectAll:      (*Editor).SelectAll,
	Copy:           func(e *Editor) { e.recordClipboard(e.Copy()) },
	Cut:            func(e *Editor) { e.recordClipboard(e.Cut()) },
	Paste:          (*Editor).pasteFromInput,
}
