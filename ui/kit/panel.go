package kit

import (
	"errors"
	"image"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/childslot"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

var errPanelBoxTheme = errors.New("kit: a panel's palette comes from its Scope, not Box.Theme")

var errPanelTitle = errors.New("kit: this panel's title belongs to its controller")

// PanelConfig supplies the palette source, box geometry and one scene child. Like
// every live skin, the palette comes from Scope; Box.Theme must be zero.
type PanelConfig struct {
	Scope   *ThemeScope
	Box     Box
	Content scene.Element
	// Title and Footer project live edge labels at paint time. Leave the
	// corresponding Box field empty when providing a projection.
	Title, Footer func() string
}

// Panel combines box geometry with one scene child. It owns appearance; the scene
// performs every coordinate transform, focus change and pointer route.
// Panel must not be copied after first use; its collaborators share one live identity.
type Panel struct {
	_          identity.NoCopy
	appearance appearance
	box        Box
	// title, when set, projects a title owned by another controller. The box then
	// carries no title of its own, so the two can never disagree.
	title, footer func() string
	group         *scene.Group
}

// NewPanel composes box geometry with a child. It panics for invalid box alignment,
// a Box.Theme or a child already owned by an incompatible scene relation.
func NewPanel(config PanelConfig) *Panel {
	look := newAppearance(config.Scope)
	return newPanel(look, config.Box, config.Content, config.Title, config.Footer)
}

func newPanel(look appearance, box Box, content scene.Element, title, footer func() string) *Panel {
	p := &Panel{appearance: look, title: title, footer: footer}
	if err := p.admit(box); err != nil {
		panic(err)
	}
	p.box = box.clone()
	p.group = scene.NewGroup(scene.GroupConfig{Element: scene.ElementConfig{
		Paint:   func(frame scene.Frame) { p.presented().paint(frame.View) },
		Measure: p.measure,
	}, Layout: func(space image.Point, items []scene.Item) []image.Rectangle {
		if len(items) == 0 {
			return nil
		}
		return []image.Rectangle{p.box.InnerRect(space)}
	}})
	p.appearance.bind(p.group.Element())
	p.SetContent(content)
	return p
}

func (p *Panel) admit(box Box) error {
	if err := box.validate(); err != nil {
		return err
	}
	if box.Theme != (Theme{}) {
		return errPanelBoxTheme
	}
	if p.title != nil && box.Title != "" {
		return errPanelTitle
	}
	if p.footer != nil && box.Footer != "" {
		return errors.New("kit: this panel's footer belongs to its controller")
	}
	return nil
}

// presented is the box as this frame draws it. While the keyboard is inside the
// panel its border takes the accent, so the region that receives keys is the one
// that is marked.
func (p *Panel) presented() Box {
	box := p.box
	box.Theme = p.appearance.palette()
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
	overhead := p.box.Overhead()
	along, cross := overhead.X, overhead.Y
	if axis == layout.Down {
		along, cross = overhead.Y, overhead.X
	}
	return layout.Sum(along, p.Content().Measure(axis, layout.Remaining(across, cross)))
}

// Box returns the retained geometry. Its Theme is zero: the palette is resolved
// from the panel's scope when painting.
func (p *Panel) Box() Box { return p.box.clone() }

// SetBox panics for invalid title or footer alignment, a Box.Theme, a label on a
// panel whose label has another owner, or with scene.ErrBusy outside owner
// mutation, before the retained presentation can change.
func (p *Panel) SetBox(value Box) {
	element := p.Element()
	if err := element.CheckMutation(); err != nil {
		panic(err)
	}
	if err := p.admit(value); err != nil {
		panic(err)
	}
	p.box = value.clone()
	element.Invalidate()
}
