package base

import (
	"sync"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
)

const (
	MoveLeft      keymap.Action = "move-left"
	MoveRight     keymap.Action = "move-right"
	MoveUp        keymap.Action = "move-up"
	MoveDown      keymap.Action = "move-down"
	MoveWordLeft  keymap.Action = "move-word-left"
	MoveWordRight keymap.Action = "move-word-right"
	MoveLineStart keymap.Action = "move-line-start"
	MoveLineEnd   keymap.Action = "move-line-end"

	ExtendLeft      keymap.Action = "extend-left"
	ExtendRight     keymap.Action = "extend-right"
	ExtendUp        keymap.Action = "extend-up"
	ExtendDown      keymap.Action = "extend-down"
	ExtendWordLeft  keymap.Action = "extend-word-left"
	ExtendWordRight keymap.Action = "extend-word-right"
	ExtendLineStart keymap.Action = "extend-line-start"
	ExtendLineEnd   keymap.Action = "extend-line-end"

	DeleteBack     keymap.Action = "delete-back"
	DeleteForward  keymap.Action = "delete-forward"
	DeleteWordBack keymap.Action = "delete-word-back"
	KillToEnd      keymap.Action = "kill-to-end"
	KillToStart    keymap.Action = "kill-to-start"
	Yank           keymap.Action = "yank"
	YankPop        keymap.Action = "yank-pop"
	InsertNewline  keymap.Action = "newline"
	Undo           keymap.Action = "undo"
	Redo           keymap.Action = "redo"

	SelectAll keymap.Action = "select-all"
	Copy      keymap.Action = "copy"
	Cut       keymap.Action = "cut"
	Paste     keymap.Action = "paste"
)

const (
	SelectPrev     keymap.Action = "select-prev"
	SelectNext     keymap.Action = "select-next"
	SelectPageUp   keymap.Action = "select-page-up"
	SelectPageDown keymap.Action = "select-page-down"
	SelectFirst    keymap.Action = "select-first"
	SelectLast     keymap.Action = "select-last"
)

const (
	ScrollUp       keymap.Action = "scroll-up"
	ScrollDown     keymap.Action = "scroll-down"
	ScrollPageUp   keymap.Action = "scroll-page-up"
	ScrollPageDown keymap.Action = "scroll-page-down"
	ScrollTop      keymap.Action = "scroll-top"
	ScrollBottom   keymap.Action = "scroll-bottom"
)

const (
	Accept  keymap.Action = "accept"
	Dismiss keymap.Action = "dismiss"
)

const Close keymap.Action = "close"

const Activate keymap.Action = "activate"

const (
	Expand   keymap.Action = "expand"
	Collapse keymap.Action = "collapse"
)

const (
	NextTab keymap.Action = "next-tab"
	PrevTab keymap.Action = "prev-tab"
)

const (
	Decrease  keymap.Action = "decrease"
	Increase  keymap.Action = "increase"
	ToMinimum keymap.Action = "to-minimum"
	ToMaximum keymap.Action = "to-maximum"
)

const (
	Toggle keymap.Action = "toggle"
	Submit keymap.Action = "submit"
	Cancel keymap.Action = "cancel"
)

const (
	FocusNext keymap.Action = "focus-next"
	FocusPrev keymap.Action = "focus-prev"
)

// DefaultEditorKeys leaves Enter unbound, because the application decides whether it
// submits the text or breaks the line.
func DefaultEditorKeys() *keymap.Map {
	m := &keymap.Map{}
	for _, movement := range editorMovements {
		for _, chord := range movement.chords {
			m.Bind(movement.move, chord)
			extend := chord
			extend.Mods |= input.Shift
			m.Bind(movement.extend, extend)
		}
	}

	m.Bind(DeleteBack, input.Chord{Code: input.Backspace})
	m.Bind(DeleteForward, input.Chord{Code: input.Delete})
	// Help shows the first chord of an action, so it is the one that every terminal sends.
	m.Bind(DeleteWordBack, input.Ctrl.Rune('w'))
	m.Bind(DeleteWordBack, input.Alt.With(input.Backspace))
	m.Bind(KillToEnd, input.Ctrl.Rune('k'))
	m.Bind(KillToStart, input.Ctrl.Rune('u'))
	m.Bind(Yank, input.Ctrl.Rune('y'))
	m.Bind(YankPop, input.Alt.Rune('y'))
	m.Bind(InsertNewline, input.Alt.With(input.Enter))
	m.Bind(Undo, input.Ctrl.Rune('_'))

	// In a terminal, Ctrl+C is the interrupt, Ctrl+V quotes the next key and Ctrl+A goes to
	// the start of the line.
	m.Bind(SelectAll, input.Alt.Rune('a'))
	m.Bind(Copy, input.Alt.Rune('c'))
	m.Bind(Cut, input.Alt.Rune('x'))
	m.Bind(Paste, input.Alt.Rune('v'))
	return m
}

func DefaultListKeys() *keymap.Map {
	m := verticalKeys(verticalActions{
		up: SelectPrev, down: SelectNext,
		pageUp: SelectPageUp, pageDown: SelectPageDown,
		first: SelectFirst, last: SelectLast,
	})
	m.SetPressOnly(Activate, true)
	m.Bind(Activate, input.Chord{Code: input.Enter})
	return m
}

// DefaultPickerKeys are the keys of a list without Home and End, which stay with the query.
func DefaultPickerKeys() *keymap.Map {
	m := DefaultListKeys()
	m.Rebind(SelectFirst)
	m.Rebind(SelectLast)
	return m
}

func DefaultScrollKeys() *keymap.Map {
	return verticalKeys(verticalActions{
		up: ScrollUp, down: ScrollDown,
		pageUp: ScrollPageUp, pageDown: ScrollPageDown,
		first: ScrollTop, last: ScrollBottom,
	})
}

type verticalActions struct {
	up, down         keymap.Action
	pageUp, pageDown keymap.Action
	first, last      keymap.Action
}

func verticalKeys(actions verticalActions) *keymap.Map {
	m := &keymap.Map{}
	m.Bind(actions.up, input.Chord{Code: input.Up})
	m.Bind(actions.down, input.Chord{Code: input.Down})
	m.Bind(actions.pageUp, input.Chord{Code: input.PageUp})
	m.Bind(actions.pageDown, input.Chord{Code: input.PageDown})
	m.Bind(actions.first, input.Chord{Code: input.Home})
	m.Bind(actions.last, input.Chord{Code: input.End})
	return m
}

func DefaultCompletionKeys() *keymap.Map {
	m := DefaultListKeys()
	m.SetPressOnly(Accept, true)
	m.Bind(Accept, input.Chord{Code: input.Tab})
	m.Bind(Dismiss, input.Chord{Code: input.Esc})
	return m
}

func DefaultDialogKeys() *keymap.Map {
	m := DefaultFocusKeys()
	m.Bind(Close, input.Chord{Code: input.Esc})
	return m
}

func DefaultActivationKeys() *keymap.Map {
	m := &keymap.Map{}
	m.SetPressOnly(Activate, true)
	m.Bind(Activate, input.Chord{Code: input.Enter})
	m.Bind(Activate, input.Chord{Code: input.Character, Rune: ' '})
	return m
}

func DefaultFocusKeys() *keymap.Map {
	m := &keymap.Map{}
	m.Bind(FocusNext, input.Chord{Code: input.Tab})
	m.Bind(FocusPrev, input.Shift.With(input.Tab))
	return m
}

func DefaultTreeKeys() *keymap.Map {
	m := DefaultListKeys()
	m.Bind(Expand, input.Chord{Code: input.Right})
	m.Bind(Collapse, input.Chord{Code: input.Left})
	m.Bind(Toggle, input.Chord{Code: input.Character, Rune: ' '})
	return m
}

// DefaultTabsKeys does not use Ctrl+Tab, because without the Kitty protocol a terminal
// sends the same byte for it as for Tab.
func DefaultTabsKeys() *keymap.Map {
	m := &keymap.Map{}
	m.Bind(NextTab, input.Alt.With(input.Right))
	m.Bind(PrevTab, input.Alt.With(input.Left))
	return m
}

func DefaultSliderKeys() *keymap.Map {
	m := &keymap.Map{}
	m.Bind(Decrease, input.Chord{Code: input.Left})
	m.Bind(Decrease, input.Chord{Code: input.Down})
	m.Bind(Increase, input.Chord{Code: input.Right})
	m.Bind(Increase, input.Chord{Code: input.Up})
	m.Bind(ToMinimum, input.Chord{Code: input.Home})
	m.Bind(ToMaximum, input.Chord{Code: input.End})
	return m
}

func DefaultSettingsKeys() *keymap.Map {
	m := DefaultListKeys()
	m.Bind(Activate, input.Chord{Rune: ' '})
	m.Bind(Decrease, input.Chord{Code: input.Left})
	m.Bind(Increase, input.Chord{Code: input.Right})
	return m
}

// DefaultSettingsActions offers the adjustments of [DefaultSettingsKeys] to automation, for
// Actions in a [RowsConfig].
func DefaultSettingsActions() []RowAction {
	return []RowAction{
		{ID: scene.ActionIncrement, Label: "Increase value", Action: Increase},
		{ID: scene.ActionDecrement, Label: "Decrease value", Action: Decrease},
	}
}

func DefaultMultiSelectKeys() *keymap.Map {
	m := DefaultListKeys()
	m.Bind(Toggle, input.Chord{Code: input.Character, Rune: ' '})
	return m
}

// DefaultAcrossKeys are for options side by side on a line.
func DefaultAcrossKeys() *keymap.Map {
	m := &keymap.Map{}
	m.Bind(SelectPrev, input.Chord{Code: input.Left})
	m.Bind(SelectNext, input.Chord{Code: input.Right})
	m.Bind(Toggle, input.Chord{Code: input.Character, Rune: ' '})
	return m
}

// DefaultFormKeys submits with Enter, unless the field with the focus uses that key itself.
func DefaultFormKeys() *keymap.Map {
	m := DefaultFocusKeys()
	m.SetPressOnly(Submit, true)
	m.Bind(Submit, input.Chord{Code: input.Enter})
	m.Bind(Cancel, input.Chord{Code: input.Esc})
	return m
}

// Controls without a map of their own share these, so they must not be changed or handed
// out.
var (
	activationKeys  = sync.OnceValue(DefaultActivationKeys)
	editorKeys      = sync.OnceValue(DefaultEditorKeys)
	listKeys        = sync.OnceValue(DefaultListKeys)
	pickerKeys      = sync.OnceValue(DefaultPickerKeys)
	scrollKeys      = sync.OnceValue(DefaultScrollKeys)
	completionKeys  = sync.OnceValue(DefaultCompletionKeys)
	dialogKeys      = sync.OnceValue(DefaultDialogKeys)
	treeKeys        = sync.OnceValue(DefaultTreeKeys)
	tabsKeys        = sync.OnceValue(DefaultTabsKeys)
	sliderKeys      = sync.OnceValue(DefaultSliderKeys)
	multiSelectKeys = sync.OnceValue(DefaultMultiSelectKeys)
	acrossKeys      = sync.OnceValue(DefaultAcrossKeys)
	formKeys        = sync.OnceValue(DefaultFormKeys)
)
