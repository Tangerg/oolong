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
	// Span identifies the matched terminal cells within one visual row.
	Span struct{ Col, Width int }
	// Match identifies one query occurrence and its per-row visual spans.
	Match struct {
		Row   int
		Spans []Span
	}
)

// Result is an immutable search result tagged with the scanned content revision.
type Result struct {
	Query    string
	Revision uint64
	Matches  []Match
}

// ScanConfig supplies an immutable row snapshot and its content revision.
// Callers running Scan in a worker must keep Rows immutable for the call.
type ScanConfig struct {
	Query      string
	Regex      bool
	Rows       []text.Row
	StartRow   int
	Revision   uint64
	MaxMatches int
}

// ErrSearchRows rejects an absolute row window whose start or exclusive end cannot be addressed.
var ErrSearchRows = errors.New("base: search row window is outside the nonnegative coordinate range")

// ErrSearchLimit reports that a complete result would exceed the configured bound.
var ErrSearchLimit = errors.New("base: search match limit exceeded")

const defaultSearchMatches = 10_000

// Scan is pure work over an immutable row snapshot. It owns no goroutine or
// delivery queue; the caller chooses task lifetime and checks Revision on delivery.
// StartRow and the exclusive end of Rows must fit nonnegative int coordinates,
// or Scan returns ErrSearchRows. Zero MaxMatches uses the default budget. Exceeding it returns ErrSearchLimit,
// never a silently incomplete set which could masquerade as the whole document.
// Cancellation returns the context cause without partial matches. A regular
// expression can observe cancellation only after the regexp engine returns.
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
		// A pattern that matches empty text would still find no row to show in.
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

// location is one occurrence as a byte interval of the corpus text.
type location struct{ from, to int }

// compile returns what finds up to limit occurrences in byte order, leftmost first
// and without overlap. Case folding preserves source offsets where lowercasing
// could change UTF-8 lengths and invalidate matches.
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

// A KMP step keeps the other runes in the literal's simple-fold class
// and the longest proper prefix that is also a suffix up to this step.
// Lengths count runes. A k and a Kelvin sign occupy different byte lengths.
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
	fixedBytes int       // zero when a fold can change the byte length
	first      [256]bool // possible leading bytes, never UTF-8 continuation bytes
}

func newFoldLiteral(query string) (*foldLiteral, bool) {
	// A replacement rune also matches malformed input in the regexp engine.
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

// Only complete, non-overlapping matches need their original byte start.
// Walking back over them once keeps the total work linear.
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

// Skip impossible starts bytewise, including continuation bytes.
func (f *foldLiteral) firstAt(text string, at int) int {
	for at < len(text) && !f.first[text[at]] {
		at++
	}
	return at
}

// Check cancellation even on a long row with no possible starting byte.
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
			// Retry the same rune. An empty prefix can skip impossible starts again.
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

// Grow dense results geometrically without reserving the full
// match budget for a short or sparse document.
func appendLocation(found []location, hit location, limit int) []location {
	if len(found) == cap(found) {
		found = slices.Grow(found, min(len(found), limit-len(found)))
	}
	return append(found, hit)
}

// Only these byte ranges survive reflow. Cell coordinates belong to one
// projection and are never used to recover the start of an occurrence.
type searchHits struct {
	body      string
	locations []location
}

type searchRow struct {
	text.Row
	number    int
	continues bool
}

// A gap consumed at a soft wrap belongs to the next row. A hard
// newline and the empty match at end of input belong to this one.
func (r searchRow) ownsStart(at, end int) bool {
	return at < end || at == end && !r.continues
}

// Standalone scans accept arbitrary renderers. Apply the same display
// filtering as JoinRows when assigning columns to the matched bytes.
func (c ScanConfig) searchRows(yield func(searchRow) bool) {
	for i, row := range c.Rows {
		next := i+1 < len(c.Rows) && c.Rows[i+1].Joined
		if !yield(searchRow{Row: row.Display(), number: c.StartRow + i, continues: next}) {
			return
		}
	}
}

// Byte intervals are ordered and disjoint. Only a hit crossing a row
// boundary needs more than its one reserved span. Omitted drawables leave
// holes in physical row numbers and no bytes in the searched text.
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
	// Style alone cannot split a cluster. Reuse the searched bytes
	// for rendered spans without internal grapheme breaks.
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
