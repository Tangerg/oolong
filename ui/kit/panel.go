package kit

import (
	"errors"
	"image"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/childslot"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// PanelConfig supplies the theme source, the frame and one scene child.
type PanelConfig struct {
	Scope   *ThemeScope
	Frame   Frame
	Content scene.Element
	// Title and Footer project live edge labels at paint time. Leave the
	// corresponding Frame field empty when providing a projection.
	Title, Footer func() string
}

// Panel combines a frame with one scene child. It owns appearance; the scene
// performs every coordinate transform, focus change and pointer route.
// Panel must not be copied after first use; its collaborators share one live identity.
type Panel struct {
	_          identity.NoCopy
	appearance *appearance
	frame      Frame
	// title, when set, projects a title owned by another controller. The frame then
	// carries no title of its own, so the two can never disagree.
	title, footer func() string
	group         *scene.Group
}

// NewPanel puts a frame around a child. It panics for invalid label alignment or a
// child already owned by an incompatible scene relation.
func NewPanel(config PanelConfig) *Panel {
	p := &Panel{appearance: newAppearance(config.Scope), title: config.Title, footer: config.Footer}
	if err := p.admit(config.Frame); err != nil {
		panic(err)
	}
	p.frame = config.Frame
	p.group = scene.NewGroup(scene.GroupConfig{Element: scene.ElementConfig{
		Paint:   func(frame scene.Frame) { p.presented().paint(frame.View) },
		Measure: p.measure,
	}, Layout: func(space scene.Space, items []scene.Item) []image.Rectangle {
		if len(items) == 0 {
			return nil
		}
		return []image.Rectangle{p.box().InnerRect(space.Point)}
	}})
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

// box is the panel's frame in its current theme.
func (p *Panel) box() Box { return Box{Theme: *p.appearance.theme, Frame: p.frame} }

// presented is the box as this frame draws it. While the keyboard is inside the
// panel its border takes the accent, so the region that receives keys is the one
// that is marked.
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

// SetContent replaces the child and requests focus transfer from the old content. It panics for an invalid scene relation or mutation during presentation or observation.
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

// SetFrame panics for invalid title or footer alignment, a label on a panel whose
// label has another owner, or with scene.ErrBusy outside owner mutation, before the
// retained presentation can change.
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
