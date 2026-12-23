package grid

import (
	"testing"
	"unicode/utf8"
	"unsafe"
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

// Drawing one rune costs no copy: every cell that shows it holds the same text.
func TestCellsShareTheTextOfOneRune(t *testing.T) {
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if !utf8.ValidRune(r) {
			continue
		}
		cluster := string(r)
		first, ok := runeText(cluster)
		second, _ := runeText(cluster)
		//nolint:gosec // Allocation identity is compared without dereferencing any address.
		if !ok || first != cluster || unsafe.StringData(first) != unsafe.StringData(second) || unsafe.StringData(first) == unsafe.StringData(cluster) {
			t.Fatalf("U+%04X is held as %q (%t)", r, first, ok)
		}
	}
	for _, cluster := range []string{"", "\xff", "\xe7\xbb", "e\u0301", "\U0001F469\u200D\U0001F4BB"} {
		if text, ok := runeText(cluster); ok {
			t.Errorf("%q is held as the one rune %q", cluster, text)
		}
	}
}
