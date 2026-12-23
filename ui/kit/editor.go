package kit

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// EditorConfig describes a [base.Editor] with a prompt. Look in Behavior must be nil.
type EditorConfig struct {
	Behavior base.EditorConfig
	Scope    *ThemeScope
	// Prompt returns what stands before the text, such as [Glyphs.Prompt]. Nil means
	// nothing. It must be pure.
	Prompt func(Glyphs) string
}

// Editor is a [base.Editor] with a prompt. An Editor must not be copied after first use.
type Editor struct {
	_          identity.NoCopy
	appearance *appearance
	prompt     func(Glyphs) string
	editor     *base.Editor
	group      *scene.Group
}

// NewEditor panics for a Look in Behavior and like [base.NewEditor].
func NewEditor(config EditorConfig) *Editor {
	look := newAppearance(config.Scope)
	requireSkinOwned("editor Behavior.Look", config.Behavior.Look == nil)
	behavior := config.Behavior
	behavior.Look = look
	c := &Editor{appearance: look, prompt: config.Prompt, editor: base.NewEditor(behavior)}
	c.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: c.editor.Element(), Size: layout.Flex(1)}},
		Element: scene.ElementConfig{Measure: layout.MeasureRows(c.HeightForWidth), Paint: func(frame scene.Frame) {
			text.Of(c.lead(), c.appearance.theme.Accent).Draw(frame.View, 0, 0)
		}},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			inset := text.Width(c.lead())
			return []image.Rectangle{grid.Area(inset, 0, layout.Remaining(space.X, inset), space.Y)}
		},
	})
	c.appearance.bind(c.group.Element())
	return c
}

func (c *Editor) Controller() *base.Editor { return c.editor }

func (c *Editor) Element() scene.Element { return c.group.Element() }

func (c *Editor) HeightForWidth(width int) int {
	return c.editor.HeightForWidth(layout.Remaining(width, text.Width(c.lead())))
}

func (c *Editor) lead() string {
	if c.prompt == nil {
		return ""
	}
	return c.prompt(c.appearance.theme.Glyphs)
}

func (c *Editor) Prompt() func(Glyphs) string { return c.prompt }

func (c *Editor) SetPrompt(value func(Glyphs) string) {
	setting.Replace(c.Element(), &c.prompt, value)
}
