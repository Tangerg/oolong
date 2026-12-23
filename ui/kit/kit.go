// Package kit gives the controls of [github.com/Tangerg/oolong/ui/base] their appearance. A
// [Theme] has a style for each role and the [Glyphs] for lines and marks. The zero theme
// uses the terminal's colors and draws no lines or marks. As in base, changing a component
// while its scene is being drawn or observed panics.
package kit

// requireSkinOwned panics if the caller has set a field of Behavior that the component sets
// itself.
func requireSkinOwned(field string, unset bool) {
	if !unset {
		panic("kit: " + field + " belongs to the skin's appearance and must be left unset")
	}
}
