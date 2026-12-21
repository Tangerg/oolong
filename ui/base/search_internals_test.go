package base

import (
	"context"
	"errors"
	"math/rand/v2"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

// A plain query must find exactly what the case-folded regexp it replaces finds,
// including the folds that change a rune's UTF-8 length and malformed text.
func FuzzFoldLiteralFindsWhatCaseFoldedRegexpFinds(f *testing.F) {
	for _, seed := range []struct{ query, text string }{
		{"cat", "Cat cAT concatenate CAT"},
		{"k", "k K \u212a kk"},
		{"\u212a", "kelvin K k"},
		{"s", "s S \u017f ss"},
		{"\u03a3", "\u03c3 \u03c2 \u03a3"},
		{"aa", "aaaaa"},
		{"aaab", "aaaaaabAaAaB"},
		{"kkK!", "KKkKK! kKK!"},
		{"ababaC", "abAbabAbacabaBac"},
		{"猫猫犬", "猫猫猫猫犬猫猫犬"},
		{"KK!", "kKkKK!"},
		{"aKb", strings.Repeat("x", searchChunkBytes-2) + "aKb"},
		{"\u00e9", "e\u0301 \u00e9 \u00c9"},
		{"a", "\xff a \xe2\x82 a\xc3"},
		{"\u732b", "\u732b\u72ac\u732b"},
		{"x", ""},
	} {
		f.Add(seed.query, seed.text)
	}
	f.Fuzz(func(t *testing.T, query, text string) {
		literal, ok := newFoldLiteral(query)
		if !ok {
			return
		}
		want := regexp.MustCompile("(?i)"+regexp.QuoteMeta(query)).FindAllStringIndex(text, -1)
		got, err := literal.findAll(t.Context(), text, len(text)+1)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Fatalf("findAll(%q, %q) = %v, regexp finds %v", query, text, got, want)
		}
		for i := range got {
			if got[i].from != want[i][0] || got[i].to != want[i][1] {
				t.Fatalf("findAll(%q, %q) = %v, regexp finds %v", query, text, got, want)
			}
		}
		limited, err := literal.findAll(t.Context(), text, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(want) > 0 && (len(limited) != 1 || limited[0] != got[0]) {
			t.Fatalf("findAll(%q, %q, 1) = %v, want only %v", query, text, limited, got[0])
		}
	})
}

func TestReplacedQueryDoesNotReportAnEmptySuccess(t *testing.T) {
	replaced := errors.New("query replaced")
	for _, regex := range []bool{false, true} {
		find, err := compile(strings.Repeat("a", 511)+"b", regex)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancelCause(t.Context())
		cancel(replaced)
		got, err := find(ctx, strings.Repeat("a", 32<<10), 1)
		if !errors.Is(err, replaced) || got != nil {
			t.Fatalf("regex=%t: locations %v, err %v", regex, got, err)
		}
	}
}

// Resolving a row's columns in one pass must agree with locating every offset on
// its own, for wrapped rows, wide and combined graphemes, and empty matches.
func TestSearchSpansAreTheColumnsOfTheirOffsets(t *testing.T) {
	pieces := []string{"a", "A", "k", "\u212a", "\u017f", "\u732b", "e\u0301", "\U0001f44d\U0001f3fd", "\t", " ", "ab", "\u200b", "x\x01"}
	queries := []string{".", "a.", `\s+`, "x*", "k", "(?s).{3}", "\u732b|e"}
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // reproducibility is the point
	for range 300 {
		rows := make([]text.Row, 1+random.IntN(6))
		for i := range rows {
			for range random.IntN(5) {
				span := text.Span{Text: pieces[random.IntN(len(pieces))]}
				if random.IntN(3) == 0 {
					span.Style.Attr = grid.Bold
				}
				rows[i].Content = append(rows[i].Content, span)
			}
			rows[i].Offset = random.IntN(3)
			if i > 0 && random.IntN(2) == 0 {
				rows[i].Joined = true
				rows[i].Gap = strings.Repeat(" ", random.IntN(3))
			}
		}
		var joined strings.Builder
		for i, row := range rows {
			displayed := row.Display()
			if i > 0 {
				joined.WriteString(displayed.Separator())
			}
			joined.WriteString(displayed.Content.String())
		}
		body := joined.String()
		if got := text.JoinRows(rows); got != body {
			t.Fatalf("joined %q, want %q", got, body)
		}
		query := queries[random.IntN(len(queries))]
		if runes := []rune(body); random.IntN(2) == 0 && len(runes) > 0 {
			from := random.IntN(len(runes))
			query = regexp.QuoteMeta(string(runes[from : from+1+random.IntN(len(runes)-from)]))
		}
		var locations []location
		for _, at := range regexp.MustCompile("(?i)"+query).FindAllStringIndex(body, -1) {
			locations = append(locations, location{at[0], at[1]})
		}
		result, err := Scan(t.Context(), ScanConfig{Rows: rows, Query: query, Regex: true})
		got := result.Matches
		if err != nil {
			t.Fatal(err)
		}
		if want := matchesByOffset(rows, locations); !reflect.DeepEqual(got, want) {
			t.Fatalf("rows %q, query %q:\n got %v\nwant %v", body, query, got, want)
		}
	}
}

// rowAt finds a location's row by binary search, independently of the forward
// walk matches makes. A match in consumed wrap whitespace belongs to the next
// visible row.
func rowAt(rows []text.Row, starts []int, offset int) int {
	row := sort.Search(len(starts), func(i int) bool { return starts[i] > offset }) - 1
	if row+1 < len(rows) && rows[row+1].Joined && offset >= starts[row]+rows[row].Content.ByteLen() {
		return row + 1
	}
	return row
}

func matchesByOffset(source []text.Row, locations []location) []Match {
	rows := make([]text.Row, len(source))
	starts := make([]int, len(source))
	for i, row := range source {
		rows[i] = row.Display()
		if i > 0 {
			starts[i] = len(text.JoinRows(source[:i])) + len(rows[i].Separator())
		}
	}
	var matches []Match
	for _, found := range locations {
		first := rowAt(rows, starts, found.from)
		var spans []Span
		for i := first; i < len(rows); i++ {
			start, end := starts[i], starts[i]+rows[i].Content.ByteLen()
			if start >= found.to {
				break
			}
			lo, hi := max(found.from, start)-start, min(found.to, end)-start
			if lo > hi {
				lo, hi = 0, 0
			}
			left := columnOf(rows[i].Content, lo, lo == hi)
			right := columnOf(rows[i].Content, hi, true)
			spans = append(spans, Span{Col: rows[i].Offset + left, Width: right - left})
		}
		if spans == nil {
			spans = []Span{{Col: rows[first].Offset}}
		}
		matches = append(matches, Match{Row: first, Spans: spans})
	}
	return matches
}

func columnOf(line text.Line, offset int, roundUp bool) int {
	var start, end, left, right int
	for cluster := range line.Clusters() {
		if offset <= end {
			break
		}
		start, end = cluster.From, cluster.To
		left, right = right, text.Advance(cluster.Text, right)
	}
	if offset > end || offset > start && (offset == end || roundUp) {
		return right
	}
	return left
}
