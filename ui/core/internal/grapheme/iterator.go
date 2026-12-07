// Package grapheme keeps malformed UTF-8 outside Unicode segmentation so corrupt
// bytes cannot consume adjacent text or change its original byte coordinates.
package grapheme

import (
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

// A small first window keeps cursor queries independent of the unread tail.
// Growing by the retained candidate's size bounds rescans of long clusters.
const initialValidationBytes = 64

// Iterator retains malformed bytes as separate clusters. Removing or replacing
// them before segmentation would join text across corruption or move byte offsets.
type Iterator struct {
	source   string
	clusters graphemes.Iterator[string]
	// windowStart is where the uax29 window begins. The window is current only
	// while uax29 stands where the last cluster ended; a cluster taken without
	// it leaves the window behind, and the next one uax29 decides starts anew.
	windowStart  int
	validatedEnd int
	runEnded     bool
	// knownEnd ends the standalone rune at end when the previous cluster already
	// decoded it as the rune after itself, so a CJK run decodes each rune once.
	knownEnd int
	start    int
	end      int
}

// New defers validation so consumers that stop early do not scan the complete input.
func New(s string) Iterator {
	return Iterator{source: s, clusters: *graphemes.FromString("")}
}

// Next retains a provisional tail because more input can still change its boundary.
// Every cluster that the fast paths can decide skips uax29, wherever it falls, so
// one emoji or quotation mark does not hand the rest of a CJK line to uax29.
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
		// More input can extend the window's last cluster. Only uax29 can
		// confirm that candidate's boundary, so it remains private until then.
		i.windowStart = i.start
		i.validateMore(max(initialValidationBytes, i.validatedEnd-i.start))
		i.clusters.SetText(i.source[i.windowStart:i.validatedEnd])
	}
}

// asciiCluster reports a cluster of the one ASCII byte at the boundary end.
// Segmentation joins two ASCII bytes only as CR LF, and an ASCII byte to what
// follows only when that is not ASCII, so neither needs uax29 to rule out.
func (i *Iterator) asciiCluster() bool {
	b := i.source[i.end]
	if b >= utf8.RuneSelf || b == '\r' {
		return false
	}
	return i.end+1 == len(i.source) || i.source[i.end+1] < utf8.RuneSelf
}

// standaloneCluster returns the size of a one-rune cluster that asciiCluster
// declines but uax29 is not needed for, or zero. Only CR LF joins two runes that
// are each ASCII or standalone, so one followed by another or by nothing ends
// its cluster, whatever came before it. That covers CJK text.
func (i *Iterator) standaloneCluster() int {
	size := 1
	if b := i.source[i.end]; b >= utf8.RuneSelf {
		if i.knownEnd > i.end {
			size = i.knownEnd - i.end
		} else if size = i.standaloneAt(i.end); size == 0 {
			return 0
		}
	} else if b == '\r' {
		return 0
	}
	next := i.end + size
	if next == len(i.source) || i.source[next] < utf8.RuneSelf {
		return size
	}
	if n := i.standaloneAt(next); n > 0 {
		i.knownEnd = next + n
		return size
	}
	return 0
}

// standaloneAt returns the size of the standalone rune at offset, or zero.
func (i *Iterator) standaloneAt(offset int) int {
	// Every standalone rune takes three bytes led by E2 through EF, so other
	// scripts are turned away before decoding.
	if b := i.source[offset]; b < 0xE2 || b > 0xEF {
		return 0
	}
	if r, size := utf8.DecodeRuneInString(i.source[offset:]); standalone(r) {
		return size
	}
	return 0
}

// standalone reports a non-ASCII rune whose Grapheme_Cluster_Break is Other: the
// ideographs and common punctuation of CJK text.
func standalone(r rune) bool {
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

// Start counts original bytes so appearance can follow the cluster's source span.
func (i *Iterator) Start() int { return i.start }

// End counts original bytes so consumers can slice the source without normalization.
func (i *Iterator) End() int { return i.end }

// Value borrows the original bytes so iteration neither allocates nor rewrites input.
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
