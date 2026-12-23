package text

import (
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/grid"
)

type Class uint8

const (
	Space Class = iota
	// Word is a letter, a digit or an underscore.
	Word
	// Han is not part of a word in another script, though no space separates them.
	Han
	// Kana is hiragana and katakana together, because a word can contain both.
	Kana
	Hangul
	// Punct is a word of one cluster.
	Punct
)

// InWord reports whether the class belongs to words.
func (c Class) InWord() bool { return c != Space && c != Punct }

func ClassOf(cluster string) Class {
	if cluster == "" {
		return Space
	}
	// The base decides. Marks on it do not change the kind of word.
	r, _ := utf8.DecodeRuneInString(cluster)
	if unicode.IsSpace(r) {
		return Space
	}
	// These scripts have word boundaries of their own.
	if r > unicode.MaxLatin1 {
		switch {
		case unicode.Is(unicode.Han, r):
			return Han
		case unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r):
			return Kana
		case unicode.Is(unicode.Hangul, r):
			return Hangul
		}
	}
	if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
		return Word
	}
	return Punct
}

// WordAt returns the word at a byte offset: the clusters around it that share its [Class].
// Punctuation is a word of one cluster, and whitespace is none. An offset inside a cluster
// counts for that cluster.
func WordAt(s string, at int) (start, end int, ok bool) {
	return Of(s, grid.Style{}).WordAt(at)
}
