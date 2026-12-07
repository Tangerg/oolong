package text

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Display returns a line untouched when every span keeps every byte, which holds
// only if joining such spans into a section keeps every byte too.
func FuzzDisplayableSpansJoinIntoDisplayableText(f *testing.F) {
	for _, seed := range []struct{ a, b string }{
		{"plain", "text"},
		{"tab\t", "\tcjk 中文"},
		{"e", "\u0301 combining"},
		{"\xe4\xb8", "\xad split rune"},
		{"ctrl\x01", "c1\u0085"},
		{"\U0001f469\u200d", "\U0001f4bb"},
	} {
		f.Add(seed.a, seed.b)
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		for _, s := range []string{a, b} {
			if want := utf8.ValidString(s) && !strings.ContainsFunc(s, droppedRune); displayable(s) != want {
				t.Fatalf("displayable(%q) = %v, want %v", s, !want, want)
			}
		}
		if !displayable(a) || !displayable(b) {
			return
		}
		for _, cluster := range Clusters(a + b) {
			if dropped(cluster) {
				t.Fatalf("%q and %q each keep every byte, but joined display drops %q", a, b, cluster)
			}
		}
	})
}
