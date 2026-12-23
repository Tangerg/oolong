package text

import "github.com/Tangerg/oolong/ui/core/grid"

// rendition tells an attribute that was never set from one that was reset. A grid.Style
// cannot, and would bring Base back.
type rendition struct {
	foreground, background grid.Color
	attributes             attributeOverrides
}

func (r rendition) resolve(base grid.Style) grid.Style {
	if !r.foreground.Default() {
		base.FG = r.foreground
	}
	if !r.background.Default() {
		base.BG = r.background
	}
	base.Attr = r.attributes.resolve(base.Attr)
	return base
}

type attributeOverrides struct{ enabled, disabled grid.Attr }

func (a *attributeOverrides) set(attributes grid.Attr, enabled bool) {
	if enabled {
		a.enabled |= attributes
		a.disabled &^= attributes
		return
	}
	a.enabled &^= attributes
	a.disabled |= attributes
}

func (a *attributeOverrides) resolve(base grid.Attr) grid.Attr {
	return base&^a.disabled | a.enabled
}
