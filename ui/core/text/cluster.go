package text

import (
	"iter"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/internal/grapheme"
	"github.com/Tangerg/oolong/ui/core/layout"
)

// Width is the number of columns s takes from column zero, with tabs expanded.
func Width(s string) int { return Advance(s, 0) }

// Advance returns the column after s, drawn from col. Pass the column of s in its line, on
// which tabs depend.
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

// plainASCII reports whether every byte is one printable cluster of one column.
func plainASCII(s string) bool {
	for i := range len(s) {
		if !plainASCIIByte(s[i]) {
			return false
		}
	}
	return true
}

func plainASCIIByte(b byte) bool { return b >= ' ' && b <= '~' }

// dropped reports a cluster that is not shown. [Printable] keeps a marker for a malformed
// byte instead, because it cleans text that is stored.
func dropped(cluster string) bool {
	if !utf8.ValidString(cluster) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(cluster)
	return droppedRune(r)
}

// displayable reports whether every byte of s is shown. Joining such strings gives another
// one.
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

// separable reports whether section can be drawn span by span with the same clusters.
func separable(section Line) bool {
	for _, span := range section {
		if !grapheme.Separable(span.Text) {
			return false
		}
	}
	return true
}

func droppedRune(r rune) bool { return r != '\t' && unicode.IsControl(r) }

func printableRune(r rune) bool { return !droppedRune(r) }

// Clusters yields each cluster of s with its offset. A malformed byte is a cluster of width
// zero.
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

// NormalizeOffset limits at to s and moves it out of a cluster: to its end for Forward, to
// its start for Backward. It panics for an unknown affinity. [Line.NormalizeOffset] does the
// same for text with spans.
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

// IsClusterBoundary reports whether at separates two clusters of s or is one of its ends.
func IsClusterBoundary(s string, at int) bool {
	if at < 0 || at > len(s) {
		return false
	}
	// Only the first rune after at matters. A long combining sequence would otherwise be
	// walked for every forced break.
	end := at + min(utf8.UTFMax, len(s)-at)
	return NextCluster(s[:end], at-1) == at
}

// Joins reports whether a cluster spans the seam of left+right, also when the seam cuts a
// UTF-8 encoding.
func Joins(left, right string) bool { return grapheme.Joins(left, right) }

// NextCluster returns the offset after the cluster at i. Like [Clusters] it reads the text
// as written, whereas a [Line] steps over what it does not show.
func NextCluster(s string, i int) int { return grapheme.Next(s, i) }

// PrevCluster returns the offset of the cluster that ends at i.
func PrevCluster(s string, i int) int { return grapheme.Prev(s, i) }

// Within printable ASCII, bytes are columns. The next byte is checked as well: it could join
// the last cluster, or be dropped and expose something that does.
func asciiPrefix(s string, limit int) (int, bool) {
	n := min(len(s), limit)
	return n, (n == len(s) || plainASCIIByte(s[n])) && plainASCII(s[:n])
}

// ColumnOf returns the column at byte i. Inside a cluster that is the column after it.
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

// OffsetAt returns the offset of the last cluster boundary at or before col.
func OffsetAt(s string, col int) int {
	if col <= 0 {
		return 0
	}
	if offset, ok := asciiPrefix(s, col); ok {
		return offset
	}
	return Of(s, grid.Style{}).clusterOffset(col)
}
