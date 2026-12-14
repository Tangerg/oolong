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

// DialogConfig supplies open state, semantic text and one content relation. Place and Backdrop are pure presentation callbacks; keys and outside presses request the same Dismiss transition.
type DialogConfig struct {
	// Layers, when supplied, mounts the dialog only while open and raises it on Show.
	Layers *Layers
	// CloseRequest handles Escape, outside dismissal and semantic dismissal.
	// A callback may decline, navigate or call Dismiss. Nil dismisses directly.
	CloseRequest       func()
	Initial            bool
	Title, Description string
	Content            scene.Element
	Place              func(image.Point) image.Rectangle
	Backdrop           func(scene.Frame)
	DismissOutside     bool
	// Dismissed runs once after the dialog actually closes, including semantic dismissal.
	Dismissed func()
	// Preview receives input for this dialog before the body, after the
	// scene has checked that the input addresses this presentation.
	Preview func(scene.Event) scene.EventResult
	Keys    *keymap.Map
}

// Dialog owns its open policy. The private modal group is its only attachment
// relation; scene owns capture, focus trapping and restoration of valid targets.
// Dialog must not be copied after first use; its collaborators share one live identity.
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
	keys           keyBinding

	group        *scene.Group
	presentation scene.Snapshot[image.Rectangle]
}

// errNoDialogContent refuses a dialog with nothing to show: a modal that hides the
// interface behind it must give the user something to answer.
var errNoDialogContent = errors.New("base: dialog requires content")

// NewDialog constructs a modal controller. It panics for empty content or, when initially open, content already owned by another scene relation.
func NewDialog(config DialogConfig) *Dialog {
	if config.Content.IsZero() {
		panic(errNoDialogContent)
	}
	d := &Dialog{layers: config.Layers, closeRequest: config.CloseRequest, title: strings.Clone(config.Title), detail: strings.Clone(config.Description), parked: config.Content, place: config.Place, backdrop: config.Backdrop, dismissOutside: config.DismissOutside, dismissed: config.Dismissed, keys: keyBinding{current: config.Keys}}
	d.ensure(config.Preview)
	if config.Initial {
		d.Show()
	}
	return d
}

func (d *Dialog) ensure(preview func(scene.Event) scene.EventResult) {
	if d.group != nil {
		return
	}
	dismiss := scene.NewAction(scene.ActionConfig[struct{}, struct{}]{ID: scene.ActionDismiss, Label: "Dismiss", Availability: func(struct{}) scene.Availability {
		if !d.Open() {
			return scene.Unavailable("dialog is closed")
		}
		return scene.Availability{}
	}, Run: func(context.Context, struct{}) (scene.ActionResult[struct{}], error) {
		return scene.ActionResult[struct{}]{State: scene.AppliedIf(d.requestClose())}, nil
	}})
	d.group = scene.NewGroup(scene.GroupConfig{
		Overlay: true, Modal: true,
		Element: scene.ElementConfig{
			Enabled: d.Open, Handle: d.handleEvent, Preview: preview,
			Content: func() scene.ContentVersion { return scene.ContentVersion{Revision: d.version} },
			Paint: func(frame scene.Frame) {
				if !d.Open() {
					return
				}
				area := d.placement(frame.Bounds().Size())
				if d.backdrop != nil {
					d.backdrop(frame)
				}
				d.presentation.Stage(frame, area)
			}, Semantics: func() scene.Semantic {
				state := scene.SemanticState(0)
				if d.Open() {
					state = scene.StateOpen
				}
				return scene.Semantic{Role: scene.RoleDialog, Name: d.title, Description: d.detail, State: state}
			}, Actions: []scene.ActionBinding{dismiss.Binding()},
		},
		Layout: func(space image.Point, items []scene.Item) []image.Rectangle {
			if len(items) == 0 {
				return nil
			}
			return []image.Rectangle{d.placement(space)}
		},
	})
	d.keys.attach(d.group.Element())
}

func (d *Dialog) placement(space image.Point) image.Rectangle {
	if d.place != nil {
		return d.place(space)
	}
	return image.Rectangle{Max: space}
}

func (d *Dialog) Element() scene.Element {
	d.ensure(nil)
	return d.group.Element()
}

// Open reports the current open policy.
func (d *Dialog) Open() bool {
	_, open := d.group.At(0)
	return open
}

// DialogPresentation identifies one showing of a dialog, including when
// the host reuses the same mounted controls for another decision.
type DialogPresentation struct {
	dialog  *Dialog
	version uint64
}

// Presentation captures the current showing for a delayed callback.
func (d *Dialog) Presentation() DialogPresentation {
	if !d.Open() {
		return DialogPresentation{}
	}
	return DialogPresentation{dialog: d, version: d.version}
}

// Valid reports whether the same showing is still open on the UI owner.
func (p DialogPresentation) Valid() bool {
	return p.dialog != nil && p.dialog.version == p.version && p.dialog.Open()
}

// Show begins a new presentation, even if the content is already mounted.
// It reports whether the dialog was closed before. It panics for missing or foreign-owned content, or during presentation or observation.
// It also panics with [scene.ErrCleanupPending] when the content was detached in the same owner turn and its
// lifecycle callbacks have not been flushed: reopening must wait for that cleanup, and an open dialog replaces
// its content through [Dialog.SetContent] instead of Dismiss followed by Show.
func (d *Dialog) Show() bool {
	if d.Open() {
		requireMutable(d.Element())
		d.keys.Reset(func() {
			d.version++
			d.Element().Invalidate()
		})
		if d.layers != nil {
			d.layers.Show(d.Element())
		}
		return false
	}
	d.ensure(nil)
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

// Foreground reports whether this dialog is open at the top of its layer stack.
// An unstacked dialog has no overlays to compare.
func (d *Dialog) Foreground() bool {
	if d.layers == nil {
		return d.Open()
	}
	top, ok := d.layers.Top()
	return ok && top == d.Element() && d.Open()
}

// Pause dismisses the presentation and remembers the focused descendant for
// the next Show. A removed or disabled field cannot reclaim focus.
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

// Dismiss closes the modal group, lets scene restore valid focus and reports
// whether the dialog was open. It panics during presentation or observation.
func (d *Dialog) Dismiss() bool {
	if !d.Open() {
		return false
	}
	requireMutable(d.Element())
	d.keys.Reset(func() {
		d.parked = d.Content()
		// Focus settlement can unwind after the child relation has been removed.
		// The domain waiting for this dismissal must still be released in that case.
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

// Content is the one child owned by this dialog while open.
func (d *Dialog) Content() scene.Element {
	if item, ok := d.group.At(0); ok {
		return item.Element
	}
	return d.parked
}

// SetContent atomically replaces the dialog body. It panics for empty content, an invalid active child relation, or mutation during presentation or observation.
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

// SetTitle replaces the owned semantic name. It panics during presentation or observation.
func (d *Dialog) SetTitle(title string) {
	setting.AssignText(d.Element(), &d.title, title)
}

func (d *Dialog) Description() string { return d.detail }

// SetDescription replaces the owned explanation. It panics during presentation or observation.
func (d *Dialog) SetDescription(description string) {
	setting.AssignText(d.Element(), &d.detail, description)
}

// Trigger creates an ordinary button whose action requests Show; the dialog remains the only open-state owner.
func (d *Dialog) Trigger(label string) *Button {
	return NewButton(ButtonConfig{Label: label, Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
		return scene.ActionResult[struct{}]{State: scene.AppliedIf(d.Show())}, nil
	}})
}

func (d *Dialog) handleEvent(event scene.Event) scene.EventResult {
	if !d.Open() {
		return scene.EventResult{}
	}
	if mouse, ok := event.Input().(input.Mouse); ok {
		area, valid := event.Read(&d.presentation)
		if valid && mouse.Presses(input.ButtonLeft) && !mouse.Pos.In(area) && d.dismissOutside {
			d.requestClose()
			return scene.EventResult{Consumed: true}
		}
		return scene.EventResult{}
	}
	return d.keys.containerKey(event, d.Element(), dialogKeys, func(action keymap.Action) bool {
		if action != Close {
			return false
		}
		d.requestClose()
		return true
	})
}
