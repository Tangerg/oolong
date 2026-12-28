package base

import (
	"context"
	"errors"
	"image"
	"strings"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// DialogConfig describes a dialog. Place and Backdrop must be pure.
type DialogConfig struct {
	// Layers may be nil. Otherwise it holds the dialog while that is open, and Show raises it.
	Layers *Layers
	// CloseRequest runs instead of closing the dialog on Escape, on a press outside and when
	// automation dismisses it. It may call Dismiss or keep the dialog open.
	CloseRequest       func()
	Initial            bool
	Title, Description string
	Content            scene.Element
	Place              func(image.Point) image.Rectangle
	Backdrop           func(scene.Frame)
	DismissOutside     bool
	// Dismissed runs each time the dialog has closed.
	Dismissed func()
	// Keys may be nil, which uses [DefaultDialogKeys].
	Keys *keymap.Map
}

// Dialog shows its content above the interface and keeps the focus inside until it
// closes. It must not be copied after first use.
type Dialog struct {
	title, detail  string
	parked         scene.Element
	place          func(image.Point) image.Rectangle
	backdrop       func(scene.Frame)
	dismissOutside bool
	dismissed      func()
	closeRequest   func()
	layers         *Layers
	focus          scene.FocusBookmark
	version        uint64
	keys           *Bindings

	group        *scene.Group
	presentation scene.Snapshot[image.Rectangle]
}

var errNoDialogContent = errors.New("base: dialog requires content")

// NewDialog panics for empty content and, if the dialog opens at once, for content that is
// mounted elsewhere.
func NewDialog(config DialogConfig) *Dialog {
	if config.Content.IsZero() {
		panic(errNoDialogContent)
	}
	d := &Dialog{
		title:          strings.Clone(config.Title),
		detail:         strings.Clone(config.Description),
		parked:         config.Content,
		place:          config.Place,
		backdrop:       config.Backdrop,
		dismissOutside: config.DismissOutside,
		dismissed:      config.Dismissed,
		closeRequest:   config.CloseRequest,
		layers:         config.Layers,
	}
	d.group = scene.NewGroup(scene.GroupConfig{
		Overlay: true,
		Modal:   true,
		Element: scene.ElementConfig{
			Enabled:   d.Open,
			Shortcut:  d.resume,
			Handle:    d.handleEvent,
			Content:   d.contentVersion,
			Paint:     d.paint,
			Semantics: d.semantics,
			Actions:   []scene.ActionBinding{d.dismissAction()},
		},
		Layout: func(space scene.Space, items []scene.Item) []image.Rectangle {
			if len(items) == 0 {
				return nil
			}
			return []image.Rectangle{d.placement(space.Point)}
		},
	})
	d.keys = newBindings(bindingsConfig{element: d.group.Element(), keys: config.Keys, defaults: dialogKeys, do: d.do, live: d.Open})
	if config.Initial {
		d.Show()
	}
	return d
}

func (d *Dialog) paint(frame scene.Frame) {
	if !d.Open() {
		return
	}
	area := d.placement(frame.Bounds().Size())
	if d.backdrop != nil {
		d.backdrop(frame)
	}
	d.presentation.Stage(frame, area)
}

func (d *Dialog) semantics() scene.Semantic {
	var state scene.SemanticState
	if d.Open() {
		state = scene.StateOpen
	}
	return scene.Semantic{Role: scene.RoleDialog, Name: d.title, Description: d.detail, State: state, Content: d.contentVersion()}
}

func (d *Dialog) dismissAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[struct{}, struct{}]{
		ID: scene.ActionDismiss, Label: "Dismiss",
		Availability: func(struct{}) scene.Availability {
			if !d.Open() {
				return scene.Unavailable("dialog is closed")
			}
			return scene.Availability{}
		},
		Run: func(context.Context, struct{}) (scene.ActionResult[struct{}], error) {
			return scene.ActionResult[struct{}]{State: scene.AppliedIf(d.requestClose())}, nil
		},
	}).Binding()
}

func (d *Dialog) do(action keymap.Action) bool {
	if action != Close {
		return false
	}
	d.requestClose()
	return true
}

func (d *Dialog) contentVersion() scene.ContentVersion {
	return scene.ContentVersion{Revision: d.version}
}

func (d *Dialog) placement(space image.Point) image.Rectangle {
	if d.place != nil {
		return d.place(space)
	}
	return image.Rectangle{Max: space}
}

func (d *Dialog) Element() scene.Element { return d.group.Element() }

// Bindings uses [DefaultDialogKeys] until a map is set. A closed dialog uses no key.
func (d *Dialog) Bindings() *Bindings { return d.keys }

func (d *Dialog) Open() bool {
	_, open := d.group.At(0)
	return open
}

// DialogPresentation identifies one showing of a dialog, so that a late callback can tell
// whether that is still open.
type DialogPresentation struct {
	dialog  *Dialog
	version uint64
}

// Presentation returns the current showing. For a closed dialog it is not valid.
func (d *Dialog) Presentation() DialogPresentation {
	if !d.Open() {
		return DialogPresentation{}
	}
	return DialogPresentation{dialog: d, version: d.version}
}

// Valid reports whether the same showing is still open.
func (p DialogPresentation) Valid() bool {
	return p.dialog != nil && p.dialog.version == p.version && p.dialog.Open()
}

// Show opens the dialog and reports whether it was closed. If it is open already, a new
// presentation begins. Show panics for content that is empty or mounted elsewhere, and with
// [scene.ErrCleanupPending] for content that was removed earlier in the same update. To
// change the content of an open dialog, use [Dialog.SetContent].
func (d *Dialog) Show() bool {
	if d.Open() {
		requireMutable(d.Element())
		d.keys.reset(func() {
			d.version++
			d.Element().Invalidate()
		})
		if d.layers != nil {
			d.layers.Show(d.Element())
		}
		return false
	}
	if d.parked.IsZero() {
		panic(errNoDialogContent)
	}
	requireMutable(d.Element())
	d.version++
	child := d.parked
	d.parked = scene.Element{}
	if err := d.group.Set(scene.Item{Element: child, Size: layout.Flex(1)}); err != nil {
		d.parked = child
		panic(err)
	}
	if d.layers != nil {
		d.layers.Show(d.Element())
	}
	focus := d.focus
	d.focus = scene.FocusBookmark{}
	focus.Restore()
	return true
}

// Foreground reports whether the dialog is open and no other layer covers it.
func (d *Dialog) Foreground() bool {
	if d.layers == nil {
		return d.Open()
	}
	top, ok := d.layers.Top()
	return ok && top == d.Element() && d.Open()
}

// Pause dismisses the dialog and makes the next Show restore the focus inside it.
func (d *Dialog) Pause() bool {
	if !d.Open() {
		return false
	}
	requireMutable(d.Element())
	d.focus = d.Content().RememberFocus()
	return d.Dismiss()
}

func (d *Dialog) requestClose() bool {
	if d.closeRequest == nil {
		return d.Dismiss()
	}
	showing := d.Presentation()
	d.closeRequest()
	return !showing.Valid()
}

// Dismiss closes the dialog. It returns false if the dialog was closed already or has been
// opened again meanwhile. Like every change, it panics while a frame is presented, observed
// or pending.
func (d *Dialog) Dismiss() bool {
	if !d.Open() {
		return false
	}
	requireMutable(d.Element())
	d.keys.reset(func() {
		d.parked = d.Content()
		// Moving the focus can panic after the content is gone. Whoever waits for the dismissal
		// must still hear of it.
		defer func() {
			if d.Open() {
				return
			}
			if d.layers != nil {
				d.layers.Dismiss(d.Element())
			}
			if d.dismissed != nil {
				d.dismissed()
			}
		}()
		if err := d.group.Set(); err != nil {
			panic(err)
		}
	})
	return !d.Open()
}

func (d *Dialog) Content() scene.Element {
	if item, ok := d.group.At(0); ok {
		return item.Element
	}
	return d.parked
}

// SetContent replaces the content. It panics for empty content and, while the dialog is
// open, for content that is mounted elsewhere.
func (d *Dialog) SetContent(content scene.Element) {
	requireMutable(d.Element())
	if content.IsZero() {
		panic(errNoDialogContent)
	}
	if d.Open() {
		if d.Content() == content {
			return
		}
		if err := d.group.Set(scene.Item{Element: content, Size: layout.Flex(1)}); err != nil {
			panic(err)
		}
		d.version++
		return
	}
	d.focus = scene.FocusBookmark{}
	d.parked = content
	d.Element().Invalidate()
}

func (d *Dialog) Title() string { return d.title }

func (d *Dialog) SetTitle(title string) {
	setting.AssignText(d.Element(), &d.title, title)
}

func (d *Dialog) Description() string { return d.detail }

func (d *Dialog) SetDescription(description string) {
	setting.AssignText(d.Element(), &d.detail, description)
}

// Trigger returns a new button that opens the dialog.
func (d *Dialog) Trigger(label string) *Button {
	return NewButton(ButtonConfig{Label: label, Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
		return scene.ActionResult[struct{}]{State: scene.AppliedIf(d.Show())}, nil
	}})
}

func (d *Dialog) resume(event scene.Event) scene.EventResult { return d.keys.resume(event) }

func (d *Dialog) handleEvent(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok {
		return d.keys.Answer(event)
	}
	inside, shown := event.Read(&d.presentation, mouse.Pos.In)
	if !shown || inside || !d.dismissOutside || !mouse.Presses(input.ButtonLeft) {
		return scene.EventResult{}
	}
	d.requestClose()
	return scene.EventResult{Consumed: true}
}
