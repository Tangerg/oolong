package kit

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

type ButtonConfig struct {
	Behavior base.ButtonConfig
	Scope    *ThemeScope
}

// Button is a [base.Button] drawn with a theme. A Button must not be copied after first
// use.
type Button struct {
	_          identity.NoCopy
	controller *base.Button
	appearance *appearance
}

type buttonBrackets struct{ prefix, suffix string }

func (b buttonBrackets) width() int {
	return layout.Sum(text.Width(b.prefix), text.Width(b.suffix))
}

func (b *Button) brackets() buttonBrackets {
	if !b.controller.Availability().Disabled() && b.Element().Focused() {
		return buttonBrackets{prefix: "[>", suffix: "<]"}
	}
	return buttonBrackets{prefix: "[ ", suffix: " ]"}
}

func NewButton(config ButtonConfig) *Button {
	look := newAppearance(config.Scope)
	b := &Button{controller: base.NewButton(config.Behavior), appearance: look}
	element := b.controller.Element()
	element.SetPaint(b.Draw)
	element.SetMeasure(func(axis layout.Axis, _ int) int {
		if axis == layout.Down {
			return 1
		}
		return layout.Sum(text.Width(b.controller.Label()), b.brackets().width())
	})
	b.appearance.bind(element)
	return b
}

func (b *Button) Controller() *base.Button { return b.controller }

func (b *Button) Element() scene.Element { return b.controller.Element() }

func (*Button) HeightForWidth(int) int { return 1 }

func (b *Button) Draw(frame scene.Frame) {
	b.controller.Stage(frame)
	theme := b.appearance.theme
	style := theme.Text
	brackets := b.brackets()
	if b.controller.Availability().Disabled() {
		style = theme.Muted
	} else if b.Element().Focused() {
		style = style.Merge(theme.Selection).Merge(theme.Accent)
	}
	width, _ := frame.Size()
	label := text.Of(b.controller.Label(), style).Truncate(layout.Remaining(width, brackets.width()), theme.Glyphs.Ellipsis)
	frame.Fill(frame.Bounds(), style)
	x := text.Of(brackets.prefix, style).Draw(frame.View, 0, 0)
	x = layout.Sum(x, label.Draw(frame.View, x, 0))
	text.Of(brackets.suffix, style).Draw(frame.View, x, 0)
}
