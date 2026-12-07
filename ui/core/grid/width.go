package grid

import (
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/ansi"
	"github.com/Tangerg/oolong/ui/core/internal/grapheme"
	"github.com/Tangerg/oolong/ui/core/layout"
)

func graphemeWidth(s string) int {
	total := 0
	clusters := grapheme.New(s)
	for clusters.Next() {
		total = layout.Sum(total, ClusterWidth(clusters.Value()))
	}
	return total
}

// ClusterWidth is shared by measurement and drawing so terminal-column
// geometry has one authority. Width remains an estimate of terminal behavior:
// ambiguous characters use one column, an emoji presentation sequence uses two,
// and halfwidth-katakana sound marks U+FF9E and U+FF9F contribute their own
// spacing columns. Controls measure zero.
func ClusterWidth(cluster string) int {
	if len(cluster) == 1 {
		// One byte is printable ASCII, an ASCII control or a malformed byte, and
		// only the first takes a column. Most cells are this case.
		if b := cluster[0]; b >= ' ' && b < ansi.Delete {
			return 1
		}
		return 0
	}
	if r, size := utf8.DecodeRuneInString(cluster); size == len(cluster) && r != utf8.RuneError {
		// Most clusters of text that is not ASCII are one rune: an ideograph, a kana,
		// a Hangul syllable. The width table already measures controls and the
		// spacing marks as clusterWidth does, so one rune needs none of its passes.
		return runeWidth(r)
	}
	return clusterWidth(cluster)
}

// planeWidths holds the width table for the Basic Multilingual Plane a page of
// 256 runes at a time, each built the first time one of its runes is measured.
// Searching the table costs more than drawing the cell, and text in one script
// keeps to a few pages. Concurrent first uses may each build a page; the pages
// are equal, so whichever is stored last serves.
var planeWidths [256]atomic.Pointer[[256]uint8]

func runeWidth(r rune) int {
	if r > 0xFFFF {
		return max(columns.RuneWidth(r), 0)
	}
	page := planeWidths[r>>8].Load()
	if page == nil {
		page = new([256]uint8)
		first := r &^ 0xFF
		for i := range page {
			if width := columns.RuneWidth(first + rune(i)); width > 0 && width <= 2 {
				page[i] = uint8(width)
			}
		}
		planeWidths[r>>8].Store(page)
	}
	return int(page[r&0xFF])
}

func clusterWidth(cluster string) int {
	if control(cluster) {
		return 0
	}
	marks := 0
	// The dependency caps a cluster at two columns. Count spacing marks as they
	// leave the base so the same classification owns their additional columns.
	base := strings.Map(func(r rune) rune {
		if r == halfwidthKatakanaVoicedSoundMark || r == halfwidthKatakanaSemivoicedSoundMark {
			marks++
			return -1
		}
		return r
	}, cluster)
	width := max(columns.StringWidth(base), 0)
	// Test the original adjacency: removing a spacing mark cannot turn a
	// selector after that mark into a presentation request for an earlier base.
	if hasEmojiPresentation(cluster) {
		width = max(width, 2)
	}
	return layout.Sum(width, marks)
}

// Reject control bytes before they enter a cell: repaint writes cell content
// verbatim, so a stored Escape or tab would become an instruction instead of text.
func control(cluster string) bool {
	if cluster == "" {
		return false
	}
	if !utf8.ValidString(cluster) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(cluster)
	return unicode.IsControl(r)
}
