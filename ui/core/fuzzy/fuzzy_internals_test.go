package fuzzy

import (
	"testing"
)

func TestSeparatorsAreWhatStartsAWordAndNotCase(t *testing.T) {
	for _, prev := range []rune{' ', '\t', '_', '-', '.', '/', ':'} {
		if !opensWord(prev) {
			t.Errorf("%q does not open a word", prev)
		}
	}
	for _, prev := range []rune{'a', 'Z', '0', '(', '\''} {
		if opensWord(prev) {
			t.Errorf("%q opens a word", prev)
		}
	}
}
