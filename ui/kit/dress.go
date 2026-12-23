package kit

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// Themed is a control that draws itself with the look it is given, as the collections
// and fields of package base do.
type Themed interface {
	Element() scene.Element
	DrawWith(frame scene.Frame, look base.Look)
}

// Dress gives a control its appearance: from then on its element paints it with the
// theme scope resolves to, and is painted again when that changes. Nothing else about
// the control changes, and a row painter it was configured with receives the same look.
// It panics once the element is mounted, or for a scope without an owner.
func Dress(control Themed, scope *ThemeScope) {
	look := newAppearance(scope)
	control.Element().SetPaint(func(frame scene.Frame) { control.DrawWith(frame, look.theme.Look()) })
	look.bind(control.Element())
}
