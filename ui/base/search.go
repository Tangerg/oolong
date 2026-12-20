package base

import (
	"cmp"
	"context"
	"errors"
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
	corpus, err := newSearchCorpus(ctx, config.Rows, config.StartRow)
	if err != nil {
		return result, err
	}
	found, err := findLocations(ctx, find, corpus.text, limit)
	if err != nil || len(found) == 0 {
		return result, err
	}
	result.Matches, err = corpus.matches(ctx, found)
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

// Rows address the same bytes given to the matcher. Numbers are physical
// coordinates: content with no text can leave holes between projected rows.
type searchCorpus struct {
	rows []searchRow
	text string
}

type searchRow struct {
	line           text.Line
	start, end     int
	number, offset int
	joined         bool
}

func (c *searchCorpus) add(row text.Row, number int) {
	start := 0
	if i := len(c.rows); i > 0 {
		start = c.rows[i-1].end + len(row.Separator())
	}
	c.rows = append(c.rows, searchRow{
		line: row.Content, start: start, end: start + row.Content.ByteLen(),
		number: number, offset: row.Offset, joined: row.Joined,
	})
}

// Standalone scans accept arbitrary renderers. Filtering must precede
// indexing so invisible source bytes cannot become searchable.
func newSearchCorpus(ctx context.Context, source []text.Row, first int) (searchCorpus, error) {
	c := searchCorpus{rows: make([]searchRow, 0, len(source))}
	if len(source) == 1 {
		row := source[0].Display()
		c.add(row, first)
		c.text = row.Content.String()
		return c, context.Cause(ctx)
	}
	var size int
	for i, row := range source {
		if i > 0 {
			size += len(row.Separator())
		}
		size += row.Content.ByteLen()
	}
	var b strings.Builder
	b.Grow(size)
	for i, row := range source {
		if err := context.Cause(ctx); err != nil {
			return searchCorpus{}, err
		}
		row = row.Display()
		if i > 0 {
			b.WriteString(row.Separator())
		}
		c.add(row, first+i)
		for _, span := range row.Content {
			b.WriteString(span.Text)
		}
	}
	c.text = b.String()
	return c, context.Cause(ctx)
}

// Matches arrive in order and never overlap in bytes. Allocate their final
// spans first, then translate each row's endpoints together, even when two
// occurrences share a cell.
func (c *searchCorpus) matches(ctx context.Context, locations []location) ([]Match, error) {
	matches := make([]Match, len(locations))
	spans := make([]Span, len(matches))
	first := 0
	for i, found := range locations {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		for first+1 < len(c.rows) && c.rows[first+1].start <= found.from {
			first++
		}
		// A match within whitespace consumed by wrapping belongs to the
		// next row, even when none of its bytes occupy a visible column.
		if first+1 < len(c.rows) && c.rows[first+1].joined && found.from >= c.rows[first].end {
			first++
		}
		last := first
		for last+1 < len(c.rows) && c.rows[last+1].start < found.to {
			last++
		}
		n := c.rows[last].number - c.rows[first].number + 1
		if n > len(spans) {
			spans = make([]Span, max(n, len(matches)-i))
		}
		matches[i] = Match{Row: c.rows[first].number, Spans: spans[:n:n]}
		spans = spans[n:]
	}
	if err := c.project(ctx, locations, matches); err != nil {
		return nil, err
	}
	return matches, nil
}

func (c *searchCorpus) project(ctx context.Context, locations []location, matches []Match) error {
	var offsets []int
	var plain [1]text.Span
	first, last := 0, 0
	for _, row := range c.rows {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		for first < len(matches) && matches[first].Row+len(matches[first].Spans) <= row.number {
			first++
		}
		if first == len(matches) {
			break
		}
		for last < len(matches) && matches[last].Row <= row.number {
			last++
		}
		if first == last {
			continue
		}
		offsets = slices.Grow(offsets[:0], 2*(last-first))
		for _, found := range locations[first:last] {
			lo := max(found.from, row.start) - row.start
			hi := max(min(found.to, row.end)-row.start, 0)
			offsets = append(offsets, lo, hi)
		}
		// Style alone cannot split a cluster. A row with no internal
		// breaks can use the contiguous bytes already searched.
		content := row.line
		if len(content) > 1 && !slices.ContainsFunc(content[1:], func(span text.Span) bool { return span.BreakBefore }) {
			plain[0].Text = c.text[row.start:row.end]
			content = plain[:]
		}
		content.MapColumnRanges(offsets)
		for j, m := range matches[first:last] {
			left := max(layout.Translate(row.offset, offsets[2*j]), 0)
			right := max(layout.Translate(row.offset, offsets[2*j+1]), 0)
			m.Spans[row.number-m.Row] = Span{Col: left, Width: right - left}
		}
	}
	return context.Cause(ctx)
}
