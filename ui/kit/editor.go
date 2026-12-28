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
	e := &Editor{appearance: look, prompt: config.Prompt, editor: base.NewEditor(behavior)}
	e.group = scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{{Element: e.editor.Element(), Size: layout.Flex(1)}},
		Element: scene.ElementConfig{
			Measure: layout.MeasureRows(e.HeightForWidth),
			Paint:   func(frame scene.Frame) { text.Of(e.lead(), e.appearance.theme.Accent).Draw(frame.View, 0, 0) },
		},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			inset := text.Width(e.lead())
			return []image.Rectangle{grid.Area(inset, 0, layout.Remaining(space.X, inset), space.Y)}
		},
	})
	e.appearance.bind(e.group.Element())
	return e
}

func (e *Editor) Controller() *base.Editor { return e.editor }

func (e *Editor) Element() scene.Element { return e.group.Element() }

func (e *Editor) HeightForWidth(width int) int {
	return e.editor.HeightForWidth(layout.Remaining(width, text.Width(e.lead())))
}

func (e *Editor) lead() string {
	if e.prompt == nil {
		return ""
	}
	return e.prompt(e.appearance.theme.Glyphs)
}

func (e *Editor) Prompt() func(Glyphs) string { return e.prompt }

func (e *Editor) SetPrompt(value func(Glyphs) string) {
	setting.Replace(e.Element(), &e.prompt, value)
}
