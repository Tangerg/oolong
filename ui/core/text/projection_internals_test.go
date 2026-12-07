package text

import (
	"slices"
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

// A separable section is walked rune by rune instead of being joined and
// segmented. Every walk of a line's clusters must see the same clusters either way.
func FuzzSeparableSectionsWalkTheirSegmentedClusters(f *testing.F) {
	for _, seed := range []string{
		"plain ASCII", "tab\there\x01linked\ttab", "中文：“引号”\x01《书名》\t——…\x02宽\x03字",
		"a\x01́ joins across spans", "中\x02́ does not join across a break", "\xe4\xb8\x01\xad",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data string) {
		for _, section := range fuzzLine(data).sections() {
			type walked struct {
				cluster Cluster
				span    *Span
			}
			var got, want []walked
			for cluster, span := range sectionClusters(section) {
				got = append(got, walked{cluster, span})
			}
			for cluster, span := range styledClusters(section, projectDisplay(section.String())) {
				want = append(want, walked{cluster, span})
			}
			if !slices.Equal(got, want) {
				t.Fatalf("section %q walks %v, want %v", section, got, want)
			}
		}
	})
}
