package kit

import (
	"image"
	"slices"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// EditorConfig carries the [base.EditorConfig] in Behavior and adds the prompt and
// help appearance. The skin draws the field with its theme, so Behavior.Look must be
// left zero.
type EditorConfig struct {
	Behavior base.EditorConfig
	Scope    *ThemeScope
	// Prompt picks what stands before the text from the theme's glyphs, such as
	// [Glyphs.Prompt]. Nil leaves nothing. It runs during measurement and drawing and
	// must be observationally pure.
	Prompt func(Glyphs) string
	Hints  []keymap.Action
}

// Editor dresses one [base.Editor] with a prompt and help. Scene supplies the inset
// transform, so this component has no private pointer or keyboard forwarding path.
// Editor must not be copied after first use; its collaborators share one live identity.
type Editor struct {
	_          identity.NoCopy
	appearance *appearance
	prompt     func(Glyphs) string
	hints      []keymap.Action
	editor     *base.Editor
	group      *scene.Group
}

// NewEditor panics for a Behavior that [base.NewEditor] refuses or that sets Look.
// Behavior.MaxRows means what it means for a [base.Editor]: zero leaves the field
// unlimited, so an editor that should stay short sets its cap.
func NewEditor(config EditorConfig) *Editor {
	look := newAppearance(config.Scope)
	requireSkinOwned("editor Behavior.Look", config.Behavior.Look == (base.Look{}))
	c := &Editor{
		appearance: look, prompt: config.Prompt, hints: slices.Clone(config.Hints),
		editor: base.NewEditor(config.Behavior),
	}
	c.editor.Element().SetPaint(func(frame scene.Frame) { c.editor.DrawWith(frame, c.appearance.theme.Look()) })
	c.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: c.editor.Element(), Size: layout.Flex(1)}},
		Element: scene.ElementConfig{Measure: layout.MeasureRows(c.HeightForWidth), Paint: func(frame scene.Frame) {
			text.Of(c.lead(), c.appearance.theme.Accent).Draw(frame.View, 0, 0)
			c.help().drawFooter(frame.View)
		}},
		Layout: func(space image.Point, _ []scene.Item) []image.Rectangle {
			inset := text.Width(c.lead())
			return []image.Rectangle{grid.Area(inset, 0, layout.Remaining(space.X, inset), layout.Remaining(space.Y, c.help().HeightForWidth(space.X)))}
		},
	})
	c.appearance.bind(c.group.Element())
	return c
}

func (c *Editor) Controller() *base.Editor { return c.editor }

func (c *Editor) Element() scene.Element { return c.group.Element() }

func (c *Editor) HeightForWidth(width int) int {
	rows := c.editor.HeightForWidth(layout.Remaining(width, text.Width(c.lead())))
	return layout.Sum(rows, c.help().HeightForWidth(width))
}

// lead is what the prompt reads as in the current theme.
func (c *Editor) lead() string {
	if c.prompt == nil {
		return ""
	}
	return c.prompt(c.appearance.theme.Glyphs)
}

func (c *Editor) help() Help {
	return Help{Theme: *c.appearance.theme, Keys: KeysFunc(c.editor.KeysFor), Show: c.hints}
}

func (c *Editor) Prompt() func(Glyphs) string { return c.prompt }

// SetPrompt panics with scene.ErrBusy outside owner mutation: retained
// presentation must stay stable during observation and frame preparation.
func (c *Editor) SetPrompt(value func(Glyphs) string) {
	setting.Replace(c.Element(), &c.prompt, value)
}

func (c *Editor) Hints() []keymap.Action { return slices.Clone(c.hints) }

// SetHints panics with scene.ErrBusy outside owner mutation: retained
// presentation must stay stable during observation and frame preparation.
func (c *Editor) SetHints(value []keymap.Action) {
	setting.Replace(c.Element(), &c.hints, slices.Clone(value))
}
