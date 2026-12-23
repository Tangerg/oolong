package fuzzy_test

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/fuzzy"
)

func TestAPatternHasToBeASubsequence(t *testing.T) {
	for _, tc := range []struct {
		pattern, candidate string
		matches            bool
	}{
		{"", "anything", true},
		{"abc", "abc", true},
		{"abc", "a-b-c", true},
		{"abc", "acb", false},
		{"abcd", "abc", false},
		{"ABC", "abc", true},
		{"abc", "ABC", true},
		{"a", "", false},
	} {
		m, ok := fuzzy.Score(tc.pattern, tc.candidate)
		if ok != tc.matches {
			t.Errorf("fuzzy.Score(%q, %q) matched = %v, want %v", tc.pattern, tc.candidate, ok, tc.matches)
		}
		if ok && tc.pattern != "" && m.Score < 1 {
			t.Errorf("fuzzy.Score(%q, %q) = %d, want a match to be worth something",
				tc.pattern, tc.candidate, m.Score)
		}
	}
}

func TestMatchedOffsetsAreWhereTheCharactersAre(t *testing.T) {
	// They are byte offsets because what asks is about to draw the candidate with them
	// picked out, and drawing walks a string by offset.
	m, ok := fuzzy.Score("hé", "chèz hér")
	if !ok {
		t.Fatal("no match")
	}
	for _, at := range m.At {
		if at >= len("chèz hér") {
			t.Fatalf("offset %d is past the candidate", at)
		}
	}
	if got := "chèz hér"[m.At[0]:]; got[:1] != "h" {
		t.Fatalf("first offset points at %q, want the h", got[:1])
	}
	if !slices.IsSorted(m.At) {
		t.Fatalf("offsets %v are not ascending", m.At)
	}
}

func TestAWordStartBeatsTheMiddleOfAWord(t *testing.T) {
	// The case that makes a palette feel right or wrong: typing "st" should find the
	// status, not the st in test.
	m, ok := fuzzy.Score("st", "test_status")
	if !ok {
		t.Fatal("no match")
	}
	if got := m.At[0]; got != 5 {
		t.Fatalf("matched at %v, want the s that begins status, at offset 5", m.At)
	}
}

func TestAnEarlierPlacementWinsWhenNothingBeatsIt(t *testing.T) {
	// The greedy answer is the right one when there is no later word to prefer.
	m, ok := fuzzy.Score("ts", "test")
	if !ok {
		t.Fatal("no match")
	}
	if want := []int{0, 2}; !slices.Equal(m.At, want) {
		t.Fatalf("matched at %v, want %v", m.At, want)
	}
}

func TestCharactersThatRunTogetherScoreBest(t *testing.T) {
	together, _ := fuzzy.Score("ab", "xxab")
	apart, _ := fuzzy.Score("ab", "xaxxb")
	if together.Score <= apart.Score {
		t.Fatalf("run together = %d, spread out = %d, want the run to win",
			together.Score, apart.Score)
	}
}

func TestAWordStartScoresBest(t *testing.T) {
	start, _ := fuzzy.Score("s", "a_start")
	middle, _ := fuzzy.Score("s", "abcsdef")
	if start.Score <= middle.Score {
		t.Fatalf("word start = %d, middle = %d, want the word start to win",
			start.Score, middle.Score)
	}
}

func TestTheSameCaseIsWorthALittleMore(t *testing.T) {
	same, _ := fuzzy.Score("S", "Session")
	other, _ := fuzzy.Score("s", "Session")
	if same.Score <= other.Score {
		t.Fatalf("same case = %d, other case = %d", same.Score, other.Score)
	}
}

func TestCaseInsensitiveMeansUnicodeCaseFolding(t *testing.T) {
	// Capital sigma and final sigma have different lowercase forms, but Unicode
	// defines them as members of the same case-folding class.
	for _, pair := range [][2]string{{"ς", "Σ"}, {"K", "K"}, {"ſ", "S"}, {"A", "a"}} {
		m, ok := fuzzy.Score(pair[0], pair[1])
		if !ok || !slices.Equal(m.At, []int{0}) {
			t.Fatalf("fuzzy.Score(%q, %q) = %+v, %v; want one folded match", pair[0], pair[1], m, ok)
		}
	}
}

func TestFilterRanksBestFirst(t *testing.T) {
	candidates := []string{"unrelated", "test_status", "status_line", "stats"}
	got := fuzzy.Filter("st", candidates)
	if len(got) != 3 {
		t.Fatalf("%d matched, want 3 (%q must not)", len(got), "unrelated")
	}
	if best := candidates[got[0].Index]; best != "status_line" && best != "stats" {
		t.Fatalf("best = %q, want one that begins with the pattern", best)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Match.Score < got[i].Match.Score {
			t.Fatalf("results are not ordered: %v", got)
		}
	}
}

func TestFilterKeepsTheOrderItWasGivenForTies(t *testing.T) {
	// Which is where a caller's own idea of importance belongs: it sorted its items
	// before asking, and equal scores must not undo that.
	candidates := []string{"ab", "ab", "ab"}
	got := fuzzy.Filter("ab", candidates)
	if len(got) != 3 {
		t.Fatalf("%d matched, want 3", len(got))
	}
	for i, r := range got {
		if r.Index != i {
			t.Fatalf("tie order = %d at %d, want the order it was given", r.Index, i)
		}
	}
}

func TestAnEmptyPatternMatchesEverythingAndHighlightsNothing(t *testing.T) {
	m, ok := fuzzy.Score("", "anything")
	if !ok || len(m.At) != 0 || m.Score != 0 {
		t.Fatalf("fuzzy.Score(\"\", …) = %+v, %v", m, ok)
	}
	all := fuzzy.FilterFunc("", []string{"a", "b"}, func(string) string {
		t.Fatal("empty pattern requested candidate text")
		return ""
	})
	if len(all) != 2 || all[0].Index != 0 || all[1].Index != 1 {
		t.Fatalf("empty pattern changed source order: %v", all)
	}
}

func TestNothingMatchesNothing(t *testing.T) {
	if got := fuzzy.Filter("zz", []string{"a", "b"}); len(got) != 0 {
		t.Fatalf("%d matched, want none", len(got))
	}
}

func TestFilterFuncRanksItemsThatAreNotStrings(t *testing.T) {
	// The reason it exists: a caller ranking its own items should not have to build a
	// parallel slice of strings and map the answers back through it.
	type file struct {
		name string
		kind int
	}
	files := []file{{name: "main.go", kind: 1}, {name: "readme", kind: 2}, {name: "makefile", kind: 3}}

	ranked := fuzzy.FilterFunc("ma", files, func(f file) string { return f.name })
	if len(ranked) != 2 {
		t.Fatalf("got %d matches, want the two names holding \"ma\"", len(ranked))
	}
	for _, r := range ranked {
		if r.Index < 0 || r.Index >= len(files) {
			t.Fatalf("index %d does not address the items it was given", r.Index)
		}
	}
	for _, r := range ranked {
		got := files[r.Index]
		// The whole item comes back, not the string it was ranked by.
		if got.kind == 0 || !strings.HasPrefix(got.name, "ma") {
			t.Fatalf("index %d addresses %+v, want one of the names holding \"ma\"", r.Index, got)
		}
	}
}

func TestMatcherOwnsThePatternAndReturnsIndependentOffsets(t *testing.T) {
	var empty fuzzy.Matcher
	if score, ok := empty.BestScore([]string{""}); !ok || score != 0 {
		t.Fatalf("empty pattern = %d, %t", score, ok)
	}
	if _, ok := empty.BestScore(nil); ok {
		t.Fatal("matched an empty collection")
	}

	matcher := fuzzy.NewMatcher("mé")
	first, ok := matcher.Score("un mémo")
	if !ok {
		t.Fatal("missing first match")
	}
	if _, matched := matcher.Score("m"); matched {
		t.Fatal("accepted a truncated candidate")
	}
	other, ok := matcher.Score("MÉ")
	if !ok || !slices.Equal(other.At, []int{0, 1}) {
		t.Fatalf("second match = %+v, %t", other, ok)
	}
	if !slices.Equal(first.At, []int{3, 4}) {
		t.Fatalf("earlier offsets changed to %v", first.At)
	}
}

func TestFilterPreservesEachCandidatesScoreAndOffsets(t *testing.T) {
	candidates := []string{"many maps", "map", "m", "readme", "made in MAPS", "ςσ", "Σ", "中.文", "\xff"}
	for _, pattern := range []string{"", "ma", "maps", "Σ", "中文", ".", "\xff", "absent"} {
		var want []fuzzy.Ranked
		for i, candidate := range candidates {
			if m, ok := fuzzy.Score(pattern, candidate); ok {
				want = append(want, fuzzy.Ranked{Index: i, Match: m})
			}
		}
		slices.SortStableFunc(want, func(a, b fuzzy.Ranked) int { return cmp.Compare(b.Match.Score, a.Match.Score) })
		matcher := fuzzy.NewMatcher(pattern)
		score, ok := matcher.BestScore(candidates)
		if ok != (len(want) > 0) || ok && score != want[0].Match.Score {
			t.Fatalf("BestScore(%q) = %d, %t, independent scores = %+v", pattern, score, ok, want)
		}
		got := fuzzy.Filter(pattern, candidates)
		if !slices.EqualFunc(got, want, func(a, b fuzzy.Ranked) bool {
			return a.Index == b.Index && a.Match.Score == b.Match.Score && slices.Equal(a.Match.At, b.Match.At)
		}) {
			t.Fatalf("Filter(%q) = %+v, independent scores = %+v", pattern, got, want)
		}
	}
}

// Rank differs from FilterFunc only in what it leaves out, so a list ordered by one
// and highlighted by the other cannot disagree with itself.
func TestRankOrdersItemsAsFilterFuncDoes(t *testing.T) {
	items := []string{"core/term/pty.go", "", "pty", "README.md", "examples/party.go", "PTY", "p/t/y"}
	text := func(item string) string { return item }
	for _, pattern := range []string{"pty", "e", "go", "absent"} {
		matcher := fuzzy.NewMatcher(pattern)
		if matcher.Pattern() != pattern {
			t.Fatalf("a matcher for %q says it looks for %q", pattern, matcher.Pattern())
		}
		want := []int{}
		for _, hit := range fuzzy.FilterFunc(pattern, items, text) {
			want = append(want, hit.Index)
		}
		if got := matcher.Rank(items, text); !slices.Equal(got, want) {
			t.Errorf("Rank(%q) = %v, want %v", pattern, got, want)
		}
	}
	every := fuzzy.NewMatcher("")
	if got := every.Rank(items, nil); !slices.Equal(got, []int{0, 1, 2, 3, 4, 5, 6}) {
		t.Errorf("an empty pattern ranked %v, want every item in its place", got)
	}
}

func BenchmarkMissingPaletteSuffix(b *testing.B) {
	label := strings.Repeat("a ", 3000)
	b.ReportAllocs()
	for b.Loop() {
		if _, ok := fuzzy.Score("absent", label); ok {
			b.Fatal("unexpected match")
		}
	}
}
