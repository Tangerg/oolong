package kit

import "github.com/Tangerg/oolong/ui/base"

// Dress gives a control of package base its appearance: from then on it draws itself
// with the theme scope resolves to, and is drawn again when that changes. A row painter
// it was configured with receives the same look, and a form or a field shares it with
// the controls in it that have none of their own. It panics for a scope without an
// owner, or during scene presentation or observation.
func Dress(control base.Themed, scope *ThemeScope) {
	look := newAppearance(scope)
	control.SetLook(look)
	look.bind(control.Element())
}
