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

// ClusterWidth estimates how many columns a terminal gives a grapheme cluster. An
// ambiguous character takes one and an emoji presentation sequence two. The halfwidth
// katakana sound marks U+FF9E and U+FF9F add a column of their own. Control
// characters take none.
func ClusterWidth(cluster string) int {
	if len(cluster) == 1 {
		// One byte is printable ASCII, a control character or malformed.
		if b := cluster[0]; b >= ' ' && b < ansi.Delete {
			return 1
		}
		return 0
	}
	if r, size := utf8.DecodeRuneInString(cluster); size == len(cluster) && r != utf8.RuneError {
		// The width table already covers controls and sound marks for a single rune.
		return runeWidth(r)
	}
	return clusterWidth(cluster)
}

const runesPerPage = 256

// runePage holds the width and the text of consecutive runes. Each text starts at a
// multiple of [utf8.UTFMax].
type runePage struct {
	width [runesPerPage]uint8
	text  string
}

// runePages is filled one page at a time, on first use. Two goroutines may build the
// same page; the results are equal.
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

// asciiText saves the page lookup for the most common cells.
var asciiText = func() string {
	var text [utf8.RuneSelf]byte
	for i := range text {
		text[i] = byte(i)
	}
	return string(text[:])
}()

// runeText returns a one-rune cluster from the package's own storage, so that a cell
// can keep it without a copy.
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
	// A halfwidth sound mark takes its own column even after an emoji. Slicing in place
	// keeps a variation selector next to its base.
	width, start := 0, 0
	for at, r := range cluster {
		if r == halfwidthKatakanaVoicedSoundMark || r == halfwidthKatakanaSemivoicedSoundMark {
			width = layout.Sum(width, columns.StringWidth(cluster[start:at]), 1)
			start = at + utf8.RuneLen(r)
		}
	}
	return layout.Sum(width, columns.StringWidth(cluster[start:]))
}

// control finds text that must not reach a cell. Cells are written as they are, so a
// stored Escape would act as a command.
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
