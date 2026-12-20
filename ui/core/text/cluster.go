package text

import (
	"iter"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/internal/grapheme"
	"github.com/Tangerg/oolong/ui/core/layout"
)

// Width is how many columns s would occupy, with tabs expanded from column zero.
func Width(s string) int { return Advance(s, 0) }

// Advance returns the final terminal column after drawing s from col. Tabs use
// their position in the whole line even when a caller measures it in pieces
// separated at display grapheme boundaries after filtering. Negative starting
// columns count as zero.
func Advance(s string, col int) int {
	col = max(0, col)
	if plainASCII(s) {
		return layout.Sum(col, len(s))
	}
	for _, cluster := range projectDisplay(s).clusters() {
		col = advanceCluster(cluster.Text, col)
	}
	return col
}

func advanceCluster(cluster string, col int) int {
	if cluster == "\t" {
		return layout.Sum(col, TabStop-col%TabStop)
	}
	return layout.Sum(col, grid.ClusterWidth(cluster))
}

// plainASCII reports whether every byte is one printable, one-column cluster.
// Keeping that fact here lets every byte/column conversion share the common fast
// path without weakening the Unicode path used as the authority for all other text.
func plainASCII(s string) bool {
	for i := range len(s) {
		if !plainASCIIByte(s[i]) {
			return false
		}
	}
	return true
}

func plainASCIIByte(b byte) bool { return b >= ' ' && b <= '~' }

// Measurement and drawing share dropped so their widths agree. Unlike
// Printable, display projection omits malformed bytes; stored text retains a
// replacement marker for them.
func dropped(cluster string) bool {
	if !utf8.ValidString(cluster) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(cluster)
	return droppedRune(r)
}

// displayable reports whether display projection keeps every byte of s. Strings
// that each keep every byte keep them all when joined: valid UTF-8 stays valid
// under concatenation, and each rune is dropped or kept on its own.
func displayable(s string) bool {
	for i := 0; i < len(s); {
		if b := s[i]; b < utf8.RuneSelf {
			if !plainASCIIByte(b) && b != '\t' {
				return false
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 || droppedRune(r) {
			return false
		}
		i += size
	}
	return true
}

// A separable section can be drawn span by span without changing its clusters.
func separable(section Line) bool {
	for _, span := range section {
		if !grapheme.Separable(span.Text) {
			return false
		}
	}
	return true
}

// Tabs are expanded by layout; other controls must not reach terminal output.
func droppedRune(r rune) bool { return r != '\t' && unicode.IsControl(r) }

func printableRune(r rune) bool { return !droppedRune(r) }

// Clusters preserves grapheme boundaries because a cursor between a base and
// its combining mark has no display position. Malformed bytes remain separate
// zero-width clusters so later offsets still address the original input.
func Clusters(s string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		clusters := grapheme.New(s)
		for clusters.Next() {
			if !yield(clusters.Start(), clusters.Value()) {
				return
			}
		}
	}
}

// NormalizeOffset clamps a source byte offset and moves an interior offset
// to the end of its grapheme for Forward, or the start for Backward.
// Use Line.NormalizeOffset for displayed text with independent spans.
// An unknown affinity panics before clamping.
func NormalizeOffset(s string, at int, affinity Affinity) int {
	if err := affinity.Validate(); err != nil {
		panic(err)
	}
	at = min(max(at, 0), len(s))
	if affinity == Backward && at < len(s) {
		return PrevCluster(s, at+1)
	}
	return NextCluster(s, at-1)
}

// IsClusterBoundary tests a byte offset in the complete string. Concatenation can
// move boundaries without changing the total cluster count, as regional indicators
// pair with different neighbors. Out-of-range offsets are not boundaries.
func IsClusterBoundary(s string, at int) bool {
	if at < 0 || at > len(s) {
		return false
	}
	// Only the first rune on the right can affect this boundary. Avoid
	// traversing the same long combining sequence for every forced break.
	end := at + min(utf8.UTFMax, len(s)-at)
	return NextCluster(s[:end], at-1) == at
}

// Joins reports whether there is a grapheme spanning the seam between left and
// right when read as one string, including when the seam cuts a UTF-8 encoding.
func Joins(left, right string) bool { return grapheme.Joins(left, right) }

// NextCluster is the byte offset after the grapheme cluster at i, or len(s) at the
// end. Like [Clusters] and [PrevCluster] it segments the source text as written; a
// [Line] steps display clusters instead, after dropping controls that draw nothing,
// so the two agree on text [Printable] has already cleaned.
func NextCluster(s string, i int) int { return grapheme.Next(s, i) }

// PrevCluster is the byte offset of the grapheme cluster ending at i, or zero at the
// start. It segments the source text as written, as [NextCluster] does.
func PrevCluster(s string, i int) int { return grapheme.Prev(s, i) }

// Bytes and display columns coincide within a printable ASCII prefix. Check
// the next byte too: a modifier could join the last cluster and a filtered
// separator could expose one, including across a change of style.
func asciiPrefix(s string, limit int) (int, bool) {
	n := min(len(s), limit)
	return n, (n == len(s) || plainASCIIByte(s[n])) && plainASCII(s[:n])
}

// ColumnOf maps original bytes onto the filtered display. An offset inside a
// display grapheme maps after the whole atom, even when filtering joined it.
func ColumnOf(s string, i int) int {
	if i <= 0 {
		return 0
	}
	if column, ok := asciiPrefix(s, i); ok {
		return column
	}
	offsets := [...]int{i}
	Of(s, grid.Style{}).mapClusters(offsets[:], false)
	return offsets[0]
}

// OffsetAt is the original byte offset of the display boundary nearest to col,
// without going past it. It is how a click, or a cursor moving between lines of
// different lengths, finds where it lands.
func OffsetAt(s string, col int) int {
	if col <= 0 {
		return 0
	}
	if offset, ok := asciiPrefix(s, col); ok {
		return offset
	}
	return Of(s, grid.Style{}).clusterOffset(col)
}
