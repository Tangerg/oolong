// Package kit supplies appearance for [github.com/Tangerg/oolong/ui/base].
// [Theme] is the one place an application says how it looks: a style for each role
// and the [Glyphs] its furniture is drawn with. Its zero value uses terminal colors and
// draws no furniture, avoiding assumptions about the host. Text labels accept explicit
// styles for contextual roles.
package kit

// requireSkinOwned refuses a Behavior field that names an appearance slot the skin
// fills itself. Accepting it would leave a configured value that nothing ever reads.
func requireSkinOwned(field string, unset bool) {
	if !unset {
		panic("kit: " + field + " belongs to the skin's appearance and must be left unset")
	}
}
