package base

import (
	"cmp"
	"context"
	"errors"
	"iter"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

type (
	// Span is the part of a match in one row, in cells.
	Span struct{ Col, Width int }
	// Match is one occurrence. Spans[i] is its part in row Row+i.
	Match struct {
		Row   int
		Spans []Span
	}
)

type Result struct {
	Query    string
	Revision uint64
	Matches  []Match
}

// ScanConfig describes a search. Rows must not change during [Scan], and StartRow is the
// number of the first one. Zero MaxMatches means 10,000.
type ScanConfig struct {
	Query      string
	Regex      bool
	Rows       []text.Row
	StartRow   int
	Revision   uint64
	MaxMatches int
}

// ErrSearchRows reports row numbers that are negative or overflow an int.
var ErrSearchRows = errors.New("base: search row window is outside the nonnegative coordinate range")

// ErrSearchLimit reports more matches than MaxMatches.
var ErrSearchLimit = errors.New("base: search match limit exceeded")

const defaultSearchMatches = 10_000

// Scan searches rows for text or a regular expression, ignoring case. It may run on any
// goroutine; compare Revision when the result arrives. Too many matches return
// [ErrSearchLimit] instead of a part of them, and a canceled ctx returns its cause. A
// regular expression notices the cancellation only when it has finished.
func Scan(ctx context.Context, config ScanConfig) (Result, error) {
	result := Result{Query: config.Query, Revision: config.Revision}
	if config.StartRow < 0 || len(config.Rows) > math.MaxInt-config.StartRow {
		return result, ErrSearchRows
	}
	if config.MaxMatches < 0 {
		return result, errors.New("base: search limit must not be negative")
	}
	if err := context.Cause(ctx); err != nil {
		return result, err
	}
	if config.Query == "" {
		return result, nil
	}
	limit := cmp.Or(config.MaxMatches, defaultSearchMatches)
	find, err := compile(config.Query, config.Regex)
	if err != nil {
		return result, err
	}
	if len(config.Rows) == 0 {
		// Even a pattern that matches the empty text has no row to be in.
		return result, context.Cause(ctx)
	}
	body := text.JoinRows(config.Rows)
	if cause := context.Cause(ctx); cause != nil {
		return result, cause
	}
	found, err := findLocations(ctx, find, body, limit)
	if err != nil || len(found) == 0 {
		return result, err
	}
	hits := searchHits{body: body, locations: found}
	result.Matches, err = hits.project(ctx, config.searchRows)
	return result, err
}

func findLocations(ctx context.Context, find func(context.Context, string, int) ([]location, error), body string, limit int) ([]location, error) {
	count := limit
	if count < math.MaxInt {
		count++
	}
	locations, err := find(ctx, body, count)
	if err != nil {
		return nil, err
	}
	if len(locations) > limit {
		return nil, ErrSearchLimit
	}
	return locations, nil
}

// location is a byte range of the searched text.
type location struct{ from, to int }

// compile returns a function that finds up to limit matches from left to right, without
// overlap. It folds case instead of lowercasing the text, which could change byte offsets.
func compile(query string, regex bool) (func(context.Context, string, int) ([]location, error), error) {
	if !regex {
		if literal, ok := newFoldLiteral(query); ok {
			return literal.findAll, nil
		}
		query = regexp.QuoteMeta(query)
	}
	re, err := regexp.Compile("(?i)" + query)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, text string, limit int) ([]location, error) {
		found := re.FindAllStringIndex(text, limit)
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		locations := make([]location, len(found))
		for i, at := range found {
			locations[i] = location{at[0], at[1]}
		}
		return locations, nil
	}, nil
}

// foldStep is one rune of a literal for the Knuth-Morris-Pratt search. folds are the other
// runes that equal it without case. prefix is the length in runes of the longest proper
// prefix that is also a suffix here. Equal runes can differ in bytes, such as k and the
// Kelvin sign.
type foldStep struct {
	literal rune
	folds   []rune
	prefix  int
}

func (s foldStep) matches(r rune) bool {
	return s.literal == r || slices.Contains(s.folds, r)
}

type foldLiteral struct {
	steps      []foldStep
	fixedBytes int       // zero if folding can change the byte length
	first      [256]bool // possible first bytes of a match
}

func newFoldLiteral(query string) (*foldLiteral, bool) {
	// In a regular expression, U+FFFD also matches invalid UTF-8.
	if query == "" || strings.ContainsRune(query, utf8.RuneError) {
		return nil, false
	}
	n := utf8.RuneCountInString(query)
	f := &foldLiteral{steps: make([]foldStep, 0, n), fixedBytes: len(query)}
	alternatives := make([]rune, 0, n)
	for _, r := range query {
		start := len(alternatives)
		for folded := unicode.SimpleFold(r); folded != r; folded = unicode.SimpleFold(folded) {
			if utf8.RuneLen(folded) != utf8.RuneLen(r) {
				f.fixedBytes = 0
			}
			alternatives = append(alternatives, folded)
		}
		step := foldStep{literal: r, folds: alternatives[start:]}
		if i := len(f.steps); i > 0 {
			step.prefix = f.extendPrefix(f.steps[i-1].prefix, r)
		}
		f.steps = append(f.steps, step)
	}
	f.first[query[0]] = true
	var encoded [utf8.UTFMax]byte
	for _, r := range f.steps[0].folds {
		utf8.EncodeRune(encoded[:], r)
		f.first[encoded[0]] = true
	}
	return f, true
}

func (f *foldLiteral) extendPrefix(matched int, r rune) int {
	for {
		if f.steps[matched].matches(r) {
			return matched + 1
		}
		if matched == 0 {
			return 0
		}
		matched = f.steps[matched-1].prefix
	}
}

// location returns the bytes of a match, given its last rune. Walking back once per match
// keeps the total work linear.
func (f *foldLiteral) location(text string, last, size int) location {
	if f.fixedBytes != 0 {
		return location{last + size - f.fixedBytes, last + size}
	}
	start := last
	for range f.steps[1:] {
		_, n := utf8.DecodeLastRuneInString(text[:start])
		start -= n
	}
	return location{start, last + size}
}

func (f *foldLiteral) firstAt(text string, at int) int {
	for at < len(text) && !f.first[text[at]] {
		at++
	}
	return at
}

// searchChunkBytes is the distance between checks for cancellation.
const searchChunkBytes = 4096

func (f *foldLiteral) findAll(ctx context.Context, text string, limit int) ([]location, error) {
	var found []location
	matched, end := 0, min(searchChunkBytes, len(text))
	for at := 0; at < len(text) && len(found) < limit; {
		if matched == 0 {
			at = f.firstAt(text[:end], at)
		}
		if at >= end {
			if err := context.Cause(ctx); err != nil {
				return nil, err
			}
			end = at + min(searchChunkBytes, len(text)-at)
			continue
		}
		r, size := rune(text[at]), 1
		if r >= utf8.RuneSelf {
			r, size = utf8.DecodeRuneInString(text[at:])
		}
		if f.steps[matched].matches(r) {
			matched++
		} else if matched > 0 {
			matched = f.steps[matched-1].prefix
			continue
		}
		if matched == len(f.steps) {
			found = appendLocation(found, f.location(text, at, size), limit)
			matched = 0
		}
		at += size
	}
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return found, nil
}

// appendLocation doubles the capacity, but not beyond limit.
func appendLocation(found []location, hit location, limit int) []location {
	if len(found) == cap(found) {
		found = slices.Grow(found, min(len(found), limit-len(found)))
	}
	return append(found, hit)
}

// searchHits keeps the matches as byte ranges, because their cells change when the text
// wraps differently.
type searchHits struct {
	body      string
	locations []location
}

type searchRow struct {
	text.Row
	number    int
	continues bool
}

// ownsStart gives a start in the gap of a soft wrap to the next row, and one at a hard line
// break or at the end of the text to this row.
func (r searchRow) ownsStart(at, end int) bool {
	return at < end || at == end && !r.continues
}

// searchRows filters the rows for display, as [text.JoinRows] does, because Rows can come
// from any renderer.
func (c ScanConfig) searchRows(yield func(searchRow) bool) {
	for i, row := range c.Rows {
		next := i+1 < len(c.Rows) && c.Rows[i+1].Joined
		if !yield(searchRow{Row: row.Display(), number: c.StartRow + i, continues: next}) {
			return
		}
	}
}

// project relies on ordered, disjoint ranges. Each match has room for one span, and only a
// match that wraps allocates more. A row without text leaves a gap in the row numbers.
func (h searchHits) project(ctx context.Context, rows iter.Seq[searchRow]) ([]Match, error) {
	matches := make([]Match, len(h.locations))
	spans := make([]Span, len(matches))
	var offsets []int
	var plain [1]text.Span
	first, last, end := 0, 0, 0
	initial := true
	for row := range rows {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		start := end
		if !initial {
			start += len(row.Separator())
		}
		initial = false
		end = start + row.Content.ByteLen()
		for first < last && h.locations[first].to <= start {
			first++
		}
		if first == len(matches) {
			break
		}
		for last < len(matches) && row.ownsStart(h.locations[last].from, end) {
			matches[last] = Match{Row: row.number, Spans: spans[last : last+1 : last+1]}
			last++
		}
		if first == last {
			continue
		}
		offsets = slices.Grow(offsets[:0], 2*(last-first))
		for _, loc := range h.locations[first:last] {
			offsets = append(offsets, max(loc.from-start, 0), max(min(loc.to, end)-start, 0))
		}
		row.place(matches[first:last], h.body[start:end], plain[:], offsets)
	}
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	for i := range matches {
		matches[i].Spans = slices.Clip(matches[i].Spans)
	}
	return matches, nil
}

func (r searchRow) place(matches []Match, body string, plain text.Line, offsets []int) {
	// Spans that differ only in style can be measured as one, from the text already joined.
	content := r.Content
	if len(content) > 1 && !slices.ContainsFunc(content[1:], func(s text.Span) bool { return s.BreakBefore }) {
		plain[0].Text = body
		content = plain
	}
	content.MapColumnRanges(offsets)

	for i := range matches {
		m := &matches[i]
		at := r.number - m.Row
		if at >= len(m.Spans) {
			m.Spans = slices.Grow(m.Spans, at+1-len(m.Spans))[:at+1]
		}
		left := max(layout.Translate(r.Offset, offsets[2*i]), 0)
		right := max(layout.Translate(r.Offset, offsets[2*i+1]), 0)
		m.Spans[at] = Span{Col: left, Width: right - left}
	}
}
