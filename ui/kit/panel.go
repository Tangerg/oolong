package kit

import (
	"errors"
	"image"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/childslot"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

type PanelConfig struct {
	Scope   *ThemeScope
	Frame   Frame
	Content scene.Element
	// Title and Footer are called for every frame. The fields of the same name in Frame
	// must then be empty.
	Title, Footer func() string
}

// Panel puts a frame around one element of the scene. A Panel must not be copied after
// first use.
type Panel struct {
	_             identity.NoCopy
	appearance    *appearance
	frame         Frame
	title, footer func() string
	group         *scene.Group
}

// NewPanel panics for an invalid alignment, for a label that both Frame and Title or Footer
// set, and for content that is mounted elsewhere.
func NewPanel(config PanelConfig) *Panel {
	p := &Panel{appearance: newAppearance(config.Scope), title: config.Title, footer: config.Footer}
	if err := p.admit(config.Frame); err != nil {
		panic(err)
	}
	p.frame = config.Frame
	p.group = scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{
			Paint:   func(frame scene.Frame) { p.presented().paint(frame.View) },
			Measure: p.measure,
		},
		Layout: func(space scene.Space, items []scene.Item) []image.Rectangle {
			if len(items) == 0 {
				return nil
			}
			return []image.Rectangle{p.box().InnerRect(space.Point)}
		},
	})
	p.appearance.bind(p.group.Element())
	p.SetContent(config.Content)
	return p
}

func (p *Panel) admit(frame Frame) error {
	if err := frame.validate(); err != nil {
		return err
	}
	if p.title != nil && frame.Title != "" {
		return errors.New("kit: this panel's title belongs to its controller")
	}
	if p.footer != nil && frame.Footer != "" {
		return errors.New("kit: this panel's footer belongs to its controller")
	}
	return nil
}

func (p *Panel) box() Box { return Box{Theme: *p.appearance.theme, Frame: p.frame} }

// presented gives the border the accent color while the focus is inside.
func (p *Panel) presented() Box {
	box := p.box()
	if p.Element().FocusedWithin() {
		box.Theme.Border = box.Theme.Accent
	}
	if p.title != nil {
		box.Title = p.title()
	}
	if p.footer != nil {
		box.Footer = p.footer()
	}
	return box
}

func (p *Panel) Element() scene.Element { return p.group.Element() }

func (p *Panel) Content() scene.Element { return childslot.Content(p.group) }

// SetContent replaces the child and moves focus to the new one if the old one had it. It
// panics if child is mounted elsewhere.
func (p *Panel) SetContent(child scene.Element) {
	childslot.Set(p.group, child)
}

func (p *Panel) HeightForWidth(width int) int {
	return p.measure(layout.Down, width)
}

func (p *Panel) measure(axis layout.Axis, across int) int {
	overhead := p.box().Overhead()
	along, cross := overhead.X, overhead.Y
	if axis == layout.Down {
		along, cross = overhead.Y, overhead.X
	}
	return layout.Sum(along, p.Content().Measure(axis, layout.Remaining(across, cross)))
}

func (p *Panel) Frame() Frame { return p.frame }

// SetFrame panics for an invalid alignment and for a label that Title or Footer in
// [PanelConfig] provides.
func (p *Panel) SetFrame(value Frame) {
	element := p.Element()
	if err := element.CheckMutation(); err != nil {
		panic(err)
	}
	if err := p.admit(value); err != nil {
		panic(err)
	}
	p.frame = value
	element.Invalidate()
}
