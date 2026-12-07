package grid

import (
	"testing"
	"unicode/utf8"
)

// A cluster of one rune skips the passes a sequence needs, so it must measure what
// the general path measures for every scalar value, whatever the width tables say.
func TestOneRuneClustersMeasureAsSequencesDo(t *testing.T) {
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		if got, want := ClusterWidth(string(r)), clusterWidth(string(r)); got != want {
			t.Fatalf("U+%04X measures %d alone and %d as a sequence", r, got, want)
		}
	}
}
