package grid

import (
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

const runesPerPage = 256

// runePage holds what a cell needs to know about consecutive runes: the columns
// each takes and its text, encoded at a fixed stride.
type runePage struct {
	width [runesPerPage]uint8
	text  string
}

// runePages covers every rune, and each page is built when one of its runes is
// first drawn or measured. Text in one script keeps to a few pages. Concurrent
// first uses may each build a page; the pages are equal, so either can serve.
var runePages [unicode.MaxRune/runesPerPage + 1]atomic.Pointer[runePage]

func pageOf(r rune) *runePage {
	if page := runePages[r/runesPerPage].Load(); page != nil {
		return page
	}
	page := &runePage{}
	var encoded [runesPerPage * utf8.UTFMax]byte
	first := r - r%runesPerPage
	for i := range rune(runesPerPage) {
		if width := columns.RuneWidth(first + i); width > 0 && width <= 2 {
			page.width[i] = uint8(width)
		}
		utf8.EncodeRune(encoded[i*utf8.UTFMax:], first+i)
	}
	page.text = string(encoded[:])
	runePages[r/runesPerPage].Store(page)
	return page
}

func runeWidth(r rune) int { return int(pageOf(r).width[r%runesPerPage]) }

// Most cells are ASCII, where finding the page is a measurable part of drawing.
var asciiText = func() string {
	var text [utf8.RuneSelf]byte
	for i := range text {
		text[i] = byte(i)
	}
	return string(text[:])
}()

// runeText returns the text of a cluster that is one rune in storage that no
// caller owns, so a cell can keep it without a copy.
func runeText(cluster string) (string, bool) {
	if len(cluster) == 1 && cluster[0] < utf8.RuneSelf {
		return asciiText[cluster[0]:][:1], true
	}
	r, size := utf8.DecodeRuneInString(cluster)
	if size != len(cluster) || r == utf8.RuneError && size <= 1 {
		return "", false
	}
	at := r % runesPerPage * utf8.UTFMax
	return pageOf(r).text[at:][:size], true
}

func clusterWidth(cluster string) int {
	if control(cluster) {
		return 0
	}
	// A halfwidth sound mark occupies its own column even after an emoji.
	// Measuring the parts in place preserves variation-selector adjacency.
	width, start := 0, 0
	for at, r := range cluster {
		if r == halfwidthKatakanaVoicedSoundMark || r == halfwidthKatakanaSemivoicedSoundMark {
			width = layout.Sum(width, columns.StringWidth(cluster[start:at]), 1)
			start = at + utf8.RuneLen(r)
		}
	}
	return layout.Sum(width, columns.StringWidth(cluster[start:]))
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
