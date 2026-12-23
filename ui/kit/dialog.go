package kit

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// DialogConfig describes a [base.Dialog] whose content is in a panel at Where. Place and
// Backdrop in Behavior must be nil, because the dialog sets them.
type DialogConfig struct {
	Behavior base.DialogConfig
	Scope    *ThemeScope
	Where    layout.Placement
	// Fit makes the panel as high as its content, up to Where.Height or the space. The
	// dialog then grows and shrinks with its content.
	Fit bool
	// Border is that of the panel, as in [Frame].
	Border func(Glyphs) Border
}

// Dialog is a [base.Dialog] in a [Panel]. A Dialog must not be copied after first use.
type Dialog struct {
	_          identity.NoCopy
	appearance *appearance
	where      layout.Placement
	fit        bool
	controller *base.Dialog
	panel      *Panel
}

// NewDialog panics for an invalid anchor, for a Place or Backdrop in Behavior, and for
// content that is empty or mounted elsewhere.
func NewDialog(config DialogConfig) *Dialog {
	if err := config.Where.Anchor.Validate(); err != nil {
		panic(err)
	}
	look := newAppearance(config.Scope)
	requireSkinOwned("dialog Behavior.Place", config.Behavior.Place == nil)
	requireSkinOwned("dialog Behavior.Backdrop", config.Behavior.Backdrop == nil)
	d := &Dialog{appearance: look, where: config.Where, fit: config.Fit}
	d.panel = NewPanel(PanelConfig{
		Scope:   config.Scope,
		Frame:   Frame{Border: config.Border, Padding: layout.Symmetric(0, 1)},
		Content: config.Behavior.Content,
		Title:   func() string { return d.controller.Title() },
	})
	behavior := config.Behavior
	behavior.Content = d.panel.Element()
	behavior.Place = d.place
	behavior.Backdrop = func(frame scene.Frame) { d.appearance.theme.Scrim.Over(frame.View) }
	d.controller = base.NewDialog(behavior)
	d.appearance.bind(d.Element())
	return d
}

func (d *Dialog) place(space image.Point) image.Rectangle {
	bounds := d.where.In(space)
	if !d.fit || bounds.Empty() {
		return bounds
	}
	fitted := d.where
	fitted.Width = bounds.Dx()
	// A zero height would mean the whole space, so keep at least one row.
	fitted.Height = min(bounds.Dy(), max(d.panel.HeightForWidth(bounds.Dx()), 1))
	return fitted.In(space)
}

func (d *Dialog) Controller() *base.Dialog { return d.controller }

func (d *Dialog) Panel() *Panel { return d.panel }

func (d *Dialog) Element() scene.Element {
	return d.controller.Element()
}

func (d *Dialog) Where() layout.Placement { return d.where }

func (d *Dialog) Fit() bool { return d.fit }

func (d *Dialog) SetFit(value bool) { setting.Assign(d.Element(), &d.fit, value) }

// SetWhere panics for an invalid anchor.
func (d *Dialog) SetWhere(value layout.Placement) {
	if err := value.Anchor.Validate(); err != nil {
		panic(err)
	}
	setting.Assign(d.Element(), &d.where, value)
}
