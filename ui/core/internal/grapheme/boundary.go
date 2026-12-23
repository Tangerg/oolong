package grapheme

import (
	"unicode"
	"unicode/utf8"
)

// Separable reports whether s holds only printable ASCII, tabs and standalone CJK runes.
// Each of those is a cluster of its own, also next to another.
func Separable(s string) bool {
	for len(s) > 0 {
		if b := s[0]; b < utf8.RuneSelf {
			if b != '\t' && (b < ' ' || b > '~') {
				return false
			}
			s = s[1:]
			continue
		}
		size := standaloneSize(s)
		if size == 0 {
			return false
		}
		s = s[size:]
	}
	return true
}

// certainBreak reports a boundary that holds in every context. Other pairs, such as CR
// LF, combining marks and flags, need the iterator.
func certainBreak(left, right string) bool {
	if left == "" || right == "" {
		return true
	}
	l, r := left[len(left)-1], right[0]
	if l < utf8.RuneSelf && r < utf8.RuneSelf {
		return l != '\r' || r != '\n'
	}
	if r >= utf8.RuneSelf && standaloneSize(right) == 0 {
		return false
	}
	if l < utf8.RuneSelf {
		return true
	}
	last, _ := utf8.DecodeLastRuneInString(left)
	return Standalone(last)
}

// Next returns the end of the cluster containing byte at.
func Next(s string, at int) int {
	if at < 0 {
		return 0
	}
	if at >= len(s) {
		return len(s)
	}
	if certainBreak(s[:at+1], s[at+1:]) {
		return at + 1
	}
	_, end := bounds(s, at, nearbyBreak(s, at))
	return end
}

// Prev returns the start of the cluster containing the byte before at.
func Prev(s string, at int) int {
	at = min(at, len(s))
	if at <= 0 {
		return 0
	}
	if certainBreak(s[:at-1], s[at-1:]) {
		return at - 1
	}
	at--
	start, _ := bounds(s, at, nearbyBreak(s, at))
	return start
}

func nearbyBreak(s string, at int) int {
	for start := at; start > 0 && at-start < utf8.UTFMax; start-- {
		if certainBreak(s[:start], s[start:]) {
			return start
		}
	}
	if at <= initialValidationBytes {
		return 0
	}

	// The window can start inside a cluster. Missing left context can hide a join before a
	// pictograph (GB11) or consonant (GB9c), which consuming that rune restores. Only
	// regional indicators shift every later pair, so keep all of them.
	start, end := at-initialValidationBytes, at
	for start < end && !utf8.RuneStart(s[start]) {
		start++
	}
	for start < end && !utf8.RuneStart(s[end]) {
		end--
	}
	window := s[start:end]
	first, _ := utf8.DecodeRuneInString(window)
	if unicode.Is(unicode.Regional_Indicator, first) {
		return 0
	}
	// The end of the window proves nothing, so a break counts only with another after it.
	it := New(window)
	for range 2 {
		if !it.Next() || it.End() == len(window) {
			return 0
		}
	}
	return start + it.End()
}

func bounds(s string, at, start int) (int, int) {
	it := New(s[start:])
	for it.Next() {
		if end := start + it.End(); end > at {
			return start + it.Start(), end
		}
	}
	return len(s), len(s)
}

// Joins reports whether the seam of left+right falls inside a cluster. The first UTFMax
// bytes of right complete a split rune or hold the first whole one.
func Joins(left, right string) bool {
	if certainBreak(left, right) {
		return false
	}
	left = left[nearbyBreak(left, len(left)-1):]
	_, end := bounds(left+right[:min(len(right), utf8.UTFMax)], len(left)-1, 0)
	return end > len(left)
}
