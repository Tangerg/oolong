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

// CompletionConfig puts the candidates of a base completion in a popup beside the
// editor they complete.
type CompletionConfig struct {
	// Behavior finds the candidates and accepts one. It needs an Editor, and the skin
	// draws the rows with its theme, so Look must be nil.
	Behavior base.CompletionConfig
	Scope    *ThemeScope
	// Content is what the popup covers part of, with the editor somewhere inside it. The
	// popup has only this much room, so pass the page rather than the editor alone.
	Content scene.Element
	Title   string
	// MinColumns is how wide the popup is around shorter candidates, so that the title
	// and the hints fit and the width does not change with every query.
	MinColumns int
	// Hints name keys of the completion below its rows, such as [base.Accept].
	Hints []keymap.Action
}

// Completion lays a popup over an interface and passes it the keys typed at its editor
// before the editor sees them. The popup opens below the editor, or above it where more
// of it fits. A Completion must not be copied after first use: its controller retains
// this appearance.
type Completion struct {
	_          identity.NoCopy
	appearance *appearance
	controller *base.Completion
	editor     *base.Editor
	hints      []keymap.Action
	minColumns int
	panel      *Panel
	group      *scene.Group
}

// NewCompletion panics without an Editor, for Content that is empty or belongs to
// another scene relation, or for a Behavior that [base.NewCompletion] refuses or that
// sets Look.
func NewCompletion(config CompletionConfig) *Completion {
	look := newAppearance(config.Scope)
	requireSkinOwned("completion Behavior.Look", config.Behavior.Look == nil)
	if config.Behavior.Editor == nil {
		panic("kit: a completion needs Behavior.Editor to stand beside")
	}
	behavior := config.Behavior
	behavior.Look = look
	c := &Completion{
		appearance: look, controller: base.NewCompletion(behavior), editor: behavior.Editor,
		hints: slices.Clone(config.Hints), minColumns: config.MinColumns,
	}
	help := scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(func(width int) int { return c.help().HeightForWidth(width) }),
		Paint:   func(frame scene.Frame) { c.help().Draw(frame.View) },
	})
	c.panel = NewPanel(PanelConfig{
		Scope: config.Scope, Frame: Frame{Padding: layout.Symmetric(0, 1), Title: config.Title},
		Content: scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{
			{Element: c.controller.Element(), Size: layout.Measured(0, 0)},
			{Element: help, Size: layout.Measured(0, 0)},
		}}).Element(),
	})
	popup := scene.NewGroup(scene.GroupConfig{
		Items:  []scene.Item{{Element: c.panel.Element()}},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle { return []image.Rectangle{c.place(space)} },
	})
	c.group = scene.NewGroup(scene.GroupConfig{
		Overlay: true,
		Element: scene.ElementConfig{Measure: config.Content.Measure, Shortcut: c.controller.Bindings().Answer},
		Items:   []scene.Item{{Element: config.Content}, {Element: popup.Element()}},
	})
	c.appearance.bind(c.Element())
	return c
}

// place anchors the popup to the editor. Without one in sight there is nothing to
// stand beside, and the popup is not shown.
func (c *Completion) place(space scene.Space) image.Rectangle {
	editor, shown := space.Area(c.editor.Element())
	if !shown || !c.controller.Open() {
		return image.Rectangle{}
	}
	width := min(max(c.panel.Element().Measure(layout.Across, space.Y), c.minColumns), space.X)
	height := c.panel.HeightForWidth(width)
	left := min(editor.Min.X, space.X-width)
	above, below := editor.Min.Y, space.Y-editor.Max.Y
	if height > below && above > below {
		height = min(height, above)
		return grid.Area(left, editor.Min.Y-height, width, height)
	}
	return grid.Area(left, editor.Max.Y, width, min(height, below))
}

func (c *Completion) help() Help {
	return Help{Theme: *c.appearance.theme, Keys: c.controller.Bindings(), Show: c.hints}
}

func (c *Completion) Controller() *base.Completion { return c.controller }

// Element is Content with the popup over it.
func (c *Completion) Element() scene.Element { return c.group.Element() }
