// Package fuzzy finds and ranks text by the characters a pattern types in order.
package fuzzy

import (
	"cmp"
	"iter"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/internal/identity"
)

// Only the proportions between these matter.
const (
	perCharacter     = 16
	bonusWordStart   = 32
	bonusConsecutive = 24
	bonusSameCase    = 8
	penaltyGap       = 3

	// bonusStart adds to bonusWordStart, so "status_line" beats "test_status" for "st".
	bonusStart = 24
)

type Match struct {
	// Score compares only with other matches of the same pattern. Higher is better.
	Score int
	// At holds the byte offset of each matched character, ascending. A pattern can match a
	// combining mark, so an offset may fall inside a grapheme cluster.
	At []int
}

// Score matches pattern against candidate without regard to case. An empty pattern
// matches everything.
//
// It is not a full alignment search. Where a character could match in several places it
// tries the first and each one that begins a word, so a better placement between those
// can be missed.
func Score(pattern, candidate string) (Match, bool) {
	m := NewMatcher(pattern)
	return m.Score(candidate)
}

// Matcher scores candidates against one pattern and reuses its workspace. The zero
// value matches everything. A Matcher must not be copied after first use or used
// concurrently.
type Matcher struct {
	_       identity.NoCopy
	pattern string
	runes   int
	first   rune
	literal bool
	needle  []rune
	scratch []matchPoint
}

func NewMatcher(pattern string) Matcher {
	first, _ := utf8.DecodeRuneInString(pattern)
	return Matcher{pattern: pattern, first: first, literal: unicode.SimpleFold(first) == first}
}

func (m *Matcher) Pattern() string { return m.pattern }

// Score is [Score] for this pattern. The result owns its offsets.
func (m *Matcher) Score(candidate string) (Match, bool) {
	return m.match(candidate, true)
}

// BestScore is the highest score among the candidates that match.
func (m *Matcher) BestScore(candidates []string) (int, bool) {
	var best int
	var found bool
	for _, candidate := range candidates {
		if match, ok := m.match(candidate, false); ok {
			best, found = max(best, match.Score), true
		}
	}
	return best, found
}

func (m *Matcher) match(candidate string, offsets bool) (Match, bool) {
	if m.pattern == "" {
		return Match{}, true
	}
	if m.runes > len(candidate) || m.literal && !strings.ContainsRune(candidate, m.first) {
		return Match{}, false
	}
	var points []matchPoint
	var best Match
	for first := range anchors(candidate, m.first) {
		if points == nil {
			points = m.positions(len(candidate) - first.offset)
			if points == nil {
				break
			}
		}
		points[0] = first
		score, ok := extend(candidate, m.needle, points)
		if !ok {
			// Every later anchor starts inside this failed suffix.
			break
		}
		if score <= best.Score {
			continue
		}
		best.Score = score
		if !offsets {
			continue
		}
		if best.At == nil {
			best.At = make([]int, len(points))
		}
		for i, point := range points {
			best.At[i] = point.offset
		}
	}
	return best, best.Score != 0
}

func (m *Matcher) positions(available int) []matchPoint {
	// Many candidates match the first character and are too short for the rest, so nothing
	// is allocated before the pattern can fit.
	if m.runes == 0 {
		m.runes = utf8.RuneCountInString(m.pattern)
	}
	if m.runes > available {
		return nil
	}
	if m.scratch == nil {
		m.needle = []rune(m.pattern)
		m.scratch = make([]matchPoint, m.runes)
	} else {
		clear(m.scratch)
	}
	return m.scratch
}

type matchPoint struct {
	offset, index int
	char          rune
	wordStart     bool
}

func anchors(candidate string, first rune) iter.Seq[matchPoint] {
	return func(yield func(matchPoint) bool) {
		prev, index, found := rune(-1), 0, false
		for offset, char := range candidate {
			if folds(char, first) {
				if wordStart := opensWord(prev); !found || wordStart {
					found = true
					if !yield(matchPoint{offset, index, char, wordStart}) {
						return
					}
				}
			}
			prev = char
			index++
		}
	}
}

// Moving the anchor forward can only move each match forward, so a position from the
// previous anchor holds until the match before it overtakes it.
func extend(candidate string, pattern []rune, points []matchPoint) (int, bool) {
	score := 0
	for i, want := range pattern {
		if i > 0 {
			prev := points[i-1]
			if points[i].offset <= prev.offset {
				next, ok := prev.next(candidate, want)
				if !ok {
					return 0, false
				}
				points[i] = next
			}
			gap := points[i].index - prev.index - 1
			if gap == 0 {
				score += bonusConsecutive
			} else {
				score -= penaltyGap * gap
			}
		}
		p := points[i]
		score += perCharacter
		if p.wordStart {
			score += bonusWordStart
		}
		if p.offset == 0 {
			score += bonusStart
		}
		if p.char == want {
			score += bonusSameCase
		}
	}
	return max(score, 1), true
}

func (p matchPoint) next(candidate string, want rune) (matchPoint, bool) {
	prev, index := p.char, p.index
	for delta, char := range candidate[p.offset:] {
		if delta == 0 {
			continue
		}
		index++
		if folds(char, want) {
			return matchPoint{p.offset + delta, index, char, opensWord(prev)}, true
		}
		prev = char
	}
	return matchPoint{}, false
}

// folds compares under Unicode simple case folding. Lowercasing is not equivalent: the
// two lowercase forms of Greek sigma share a fold.
func folds(a, b rune) bool {
	if a == b {
		return true
	}
	if a < utf8.RuneSelf && b < utf8.RuneSelf {
		if a > b {
			a, b = b, a
		}
		return 'A' <= a && a <= 'Z' && b == a+('a'-'A')
	}
	for folded := unicode.SimpleFold(a); folded != a; folded = unicode.SimpleFold(folded) {
		if folded == b {
			return true
		}
	}
	return false
}

// A capital does not open a word: "SQL" is one word, not three.
func opensWord(prev rune) bool {
	switch prev {
	case ' ', '\t', '_', '-', '.', '/', ':':
		return true
	}
	return prev < 0
}

// Ranked is a match with the index of its candidate.
type Ranked struct {
	Index int
	Match Match
}

// Filter returns the candidates that match, best first. Equal scores keep their order.
func Filter(pattern string, candidates []string) []Ranked {
	return FilterFunc(pattern, candidates, func(s string) string { return s })
}

// FilterFunc is [Filter] over the text of each item. An empty pattern keeps every item
// in order and does not call text.
func FilterFunc[T any](pattern string, items []T, text func(T) string) []Ranked {
	q := NewMatcher(pattern)
	return q.ranked(items, text, true)
}

// Rank returns the indices of the matching items in the order of [FilterFunc], without
// collecting offsets.
func (m *Matcher) Rank[T any](items []T, text func(T) string) []int {
	ranked := m.ranked(items, text, false)
	indices := make([]int, len(ranked))
	for i, hit := range ranked {
		indices[i] = hit.Index
	}
	return indices
}

func (m *Matcher) ranked[T any](items []T, text func(T) string, offsets bool) []Ranked {
	if m.pattern == "" {
		all := make([]Ranked, len(items))
		for i := range all {
			all[i].Index = i
		}
		return all
	}
	out := []Ranked{}
	for i, item := range items {
		if match, ok := m.match(text(item), offsets); ok {
			if len(out) == cap(out) {
				// Never reserve more than the candidates that are left.
				out = slices.Grow(out, min(len(out)+1, len(items)-i))
			}
			out = append(out, Ranked{Index: i, Match: match})
		}
	}
	slices.SortStableFunc(out, func(a, b Ranked) int {
		return cmp.Compare(b.Match.Score, a.Match.Score)
	})
	return out
}
