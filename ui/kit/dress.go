package kit

import "github.com/Tangerg/oolong/ui/base"

// Dress makes a control of package base draw with the theme of scope and follow its
// changes. A form or a field passes the look on to controls without one. It panics for a
// scope without an owner.
func Dress(control base.Themed, scope *ThemeScope) {
	look := newAppearance(scope)
	control.SetLook(look)
	look.bind(control.Element())
}
