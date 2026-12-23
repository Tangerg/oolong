// Package grapheme splits text into grapheme clusters. A malformed byte is a cluster of
// its own.
package grapheme

import (
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

// A small first window keeps cursor queries independent of the text after them. Growing
// it by the size of the undecided cluster bounds how often a long one is scanned.
const initialValidationBytes = 64

// Iterator yields clusters by their byte offsets in the original text.
type Iterator struct {
	source   string
	clusters graphemes.Iterator[string]
	// windowStart is where the uax29 window begins. The window is current only while uax29
	// stands where the last cluster ended.
	windowStart  int
	validatedEnd int
	runEnded     bool
	// knownEnd is the end of the next rune if the last cluster already decoded it.
	knownEnd int
	start    int
	end      int
}

func New(s string) Iterator {
	return Iterator{source: s, clusters: *graphemes.FromString("")}
}

// Next moves to the next cluster. The fast paths decide every cluster they can, so one
// emoji does not hand the rest of a CJK line to uax29.
func (i *Iterator) Next() bool {
	if i.end == len(i.source) {
		return false
	}
	i.start = i.end
	size := 1
	if !i.asciiCluster() {
		size = i.standaloneCluster()
	}
	if size > 0 {
		i.end += size
		i.validatedEnd = max(i.validatedEnd, i.end)
		return true
	}
	if i.end == i.validatedEnd || i.windowStart+i.clusters.End() != i.end {
		if i.validatedEnd == i.end {
			i.runEnded = false
			i.validateMore(initialValidationBytes)
			if i.validatedEnd == i.end {
				i.end++
				i.validatedEnd = i.end
				return true
			}
		}
		i.windowStart = i.end
		i.clusters.SetText(i.source[i.windowStart:i.validatedEnd])
	}
	for {
		i.clusters.Next()
		end := i.windowStart + i.clusters.End()
		if end < i.validatedEnd || i.runEnded {
			i.end = end
			return true
		}
		// The window's last cluster may continue behind it, so it is not a result yet.
		i.windowStart = i.start
		i.validateMore(max(initialValidationBytes, i.validatedEnd-i.start))
		i.clusters.SetText(i.source[i.windowStart:i.validatedEnd])
	}
}

// asciiCluster reports whether the byte at end is a cluster. Two ASCII bytes join only
// as CR LF, and before anything else uax29 decides.
func (i *Iterator) asciiCluster() bool {
	b := i.source[i.end]
	if b >= utf8.RuneSelf || b == '\r' {
		return false
	}
	return i.end+1 == len(i.source) || i.source[i.end+1] < utf8.RuneSelf
}

// standaloneCluster returns the size of a one-rune cluster that asciiCluster does not
// cover, or zero when uax29 must decide. Two runes that are each ASCII or standalone join
// only as CR LF.
func (i *Iterator) standaloneCluster() int {
	size := 1
	if b := i.source[i.end]; b >= utf8.RuneSelf {
		if i.knownEnd > i.end {
			size = i.knownEnd - i.end
		} else if size = standaloneSize(i.source[i.end:]); size == 0 {
			return 0
		}
	} else if b == '\r' {
		return 0
	}
	next := i.end + size
	if next == len(i.source) || i.source[next] < utf8.RuneSelf {
		return size
	}
	if n := standaloneSize(i.source[next:]); n > 0 {
		i.knownEnd = next + n
		return size
	}
	return 0
}

func standaloneSize(s string) int {
	// Every standalone rune takes three bytes and begins with E2 to EF.
	if b := s[0]; b < 0xE2 || b > 0xEF {
		return 0
	}
	if r, size := utf8.DecodeRuneInString(s); Standalone(r) {
		return size
	}
	return 0
}

// Standalone reports a non-ASCII rune whose Grapheme_Cluster_Break is Other: the
// ideographs and common punctuation of CJK text.
func Standalone(r rune) bool {
	switch {
	case r >= 0x4E00 && r <= 0x9FFF, // CJK Unified Ideographs
		r >= 0x3400 && r <= 0x4DBF, // CJK Unified Ideographs Extension A
		r >= 0x3000 && r <= 0x3003, // ideographic space, comma, full stop and ditto mark
		r >= 0x3008 && r <= 0x3011, // CJK angle, corner and lenticular brackets
		r >= 0xFF01 && r <= 0xFF5E: // fullwidth ASCII variants
		return true
	}
	switch r {
	case 0x2014, 0x2018, 0x2019, 0x201C, 0x201D, 0x2026: // em dash, quotation marks, ellipsis
		return true
	}
	return false
}

func (i *Iterator) Start() int { return i.start }

func (i *Iterator) End() int { return i.end }

func (i *Iterator) Value() string { return i.source[i.start:i.end] }

func (i *Iterator) validateMore(budget int) {
	limit := i.validatedEnd + min(budget, len(i.source)-i.validatedEnd)
	for i.validatedEnd < limit {
		r, size := utf8.DecodeRuneInString(i.source[i.validatedEnd:])
		if r == utf8.RuneError && size == 1 {
			i.runEnded = true
			return
		}
		i.validatedEnd += size
	}
	i.runEnded = i.validatedEnd == len(i.source)
}
