package kit

import (
	"image"
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// FormConfig describes a [base.Form] with a title and help. Look in Behavior must be nil. A
// field with a look of its own keeps it.
type FormConfig struct {
	Behavior base.FormConfig
	Scope    *ThemeScope
	Hints    []keymap.Action
}

// Form is a [base.Form] with a title and help. A Form must not be copied after first use.
type Form struct {
	_          identity.NoCopy
	appearance *appearance
	hints      []keymap.Action
	controller *base.Form
	group      *scene.Group
}

// NewForm panics for a Look in Behavior and like [base.NewForm].
func NewForm(config FormConfig) *Form {
	look := newAppearance(config.Scope)
	requireSkinOwned("form Behavior.Look", config.Behavior.Look == nil)
	f := &Form{appearance: look, hints: slices.Clone(config.Hints)}
	behavior := config.Behavior
	behavior.Look = look
	f.controller = base.NewForm(behavior)
	f.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: f.controller.Element(), Size: layout.Flex(1)}},
		Element: scene.ElementConfig{
			Measure: layout.MeasureRows(f.HeightForWidth),
			Paint: func(frame scene.Frame) {
				if f.controller.Title() != "" {
					theme := f.appearance.theme
					Label{Text: f.controller.Title(), Style: theme.Heading, Ellipsis: theme.Glyphs.Ellipsis}.Draw(frame.View)
				}
				f.help().drawFooter(frame.View)
			},
		},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			top := f.titleRows()
			return []image.Rectangle{grid.Area(0, top, space.X, layout.Remaining(space.Y, top, f.help().HeightForWidth(space.X)))}
		},
	})
	f.appearance.bind(f.Element())
	return f
}

func (f *Form) Controller() *base.Form { return f.controller }

func (f *Form) Element() scene.Element { return f.group.Element() }

func (f *Form) HeightForWidth(width int) int {
	return layout.Sum(f.titleRows(), f.help().HeightForWidth(width), f.controller.HeightForWidth(width))
}

func (f *Form) titleRows() int {
	if f.controller.Title() != "" {
		return 1
	}
	return 0
}

func (f *Form) help() Help {
	return Help{Theme: *f.appearance.theme, Keys: f.controller.Bindings(), Show: f.hints}
}
