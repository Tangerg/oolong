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
	corpus, err := newSearchCorpus(ctx, config.Rows)
	if err != nil {
		return result, err
	}
	count := limit
	if count < math.MaxInt {
		count++
	}
	locations, err := find(ctx, corpus.text, count)
	if err != nil || len(locations) == 0 {
		return result, err
	}
	if len(locations) > limit {
		return result, ErrSearchLimit
	}
	result.Matches, err = corpus.matches(ctx, locations, config.StartRow)
	return result, err
}

// location is one occurrence as a byte interval of the corpus text.
type location struct{ from, to int }

type searchFunc func(context.Context, string, int) ([]location, error)

// compile returns what finds up to limit occurrences in byte order, leftmost first
// and without overlap. Case folding preserves source offsets where lowercasing
// could change UTF-8 lengths and invalidate matches.
func compile(query string, regex bool) (searchFunc, error) {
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
		if err := context.Cause(ctx); err != nil {
			return nil, err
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
	steps []foldStep
	first [256]bool // possible leading bytes, never UTF-8 continuation bytes
}

func newFoldLiteral(query string) (*foldLiteral, bool) {
	// A replacement rune also matches malformed input in the regexp engine.
	if query == "" || strings.ContainsRune(query, utf8.RuneError) {
		return nil, false
	}
	n := utf8.RuneCountInString(query)
	f := &foldLiteral{steps: make([]foldStep, 0, n)}
	alternatives := make([]rune, 0, n)
	for _, r := range query {
		start := len(alternatives)
		for folded := unicode.SimpleFold(r); folded != r; folded = unicode.SimpleFold(folded) {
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
		if !f.steps[matched].matches(r) {
			if matched > 0 {
				// Retry this rune against the surviving prefix. The text never rewinds.
				matched = f.steps[matched-1].prefix
				continue
			}
			at += size
			continue
		}
		matched++
		if matched == len(f.steps) {
			found = append(found, f.location(text, at, size))
			matched = 0
		}
		at += size
	}
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return found, nil
}

type searchCorpus struct {
	rows   []text.Row
	starts []int
	text   string
}

// Regex and geometry must see the same admitted text. A display cluster's source
// interval can cross removed controls, which cannot become searchable content.
func newSearchCorpus(ctx context.Context, source []text.Row) (searchCorpus, error) {
	corpus := searchCorpus{rows: make([]text.Row, len(source)), starts: make([]int, len(source))}
	var b strings.Builder
	for i, row := range source {
		if ctx.Err() != nil {
			return searchCorpus{}, context.Cause(ctx)
		}
		row = row.Display()
		corpus.rows[i] = row
		if i > 0 {
			b.WriteString(row.Separator())
		}
		corpus.starts[i] = b.Len()
		b.WriteString(row.Content.String())
	}
	corpus.text = b.String()
	return corpus, context.Cause(ctx)
}

// columnRequest asks for the terminal column of a byte offset in one row: the
// start or the end of one span.
type columnRequest struct {
	row, at, span int
	roundUp, end  bool
}

// matches projects byte locations onto visual spans.
func (c searchCorpus) matches(ctx context.Context, locations []location, startRow int) ([]Match, error) {
	m := matcher{
		searchCorpus: c,
		spans:        make([]Span, 0, len(locations)),
		ranges:       make([]spanRange, 0, len(locations)),
		// A row holds two requests for each match in it; size for the average row.
		requests: make([]columnRequest, 0, 2*len(locations)/len(c.rows)+2),
	}
	for _, found := range locations {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		m.add(found)
	}
	m.resolve()
	matches := make([]Match, len(m.ranges))
	for i, r := range m.ranges {
		matches[i] = Match{Row: startRow + r.row, Spans: m.spans[r.first:r.last:r.last]}
	}
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return matches, nil
}

// matcher walks the corpus forward with the locations, which arrive in byte
// order, so the rows they touch never go back. A row's column requests are
// answered in one pass over its clusters as soon as a later row is reached.
type matcher struct {
	searchCorpus
	row      int
	spans    []Span
	ranges   []spanRange
	requests []columnRequest
}

// spanRange is one match's spans in matcher.spans.
type spanRange struct{ row, first, last int }

func (m *matcher) add(found location) {
	for m.row+1 < len(m.rows) && m.starts[m.row+1] <= found.from {
		m.row++
	}
	first := m.row
	if first+1 < len(m.rows) && m.rows[first+1].Joined && found.from >= m.rowEnd(first) {
		// A match in consumed wrap whitespace belongs to the next visible row;
		// refusing it loses real source matches.
		first++
	}
	before := len(m.spans)
	for i := first; i < len(m.rows) && m.starts[i] < found.to; i++ {
		start := m.starts[i]
		lo, hi := max(found.from, start)-start, min(found.to, m.rowEnd(i))-start
		if lo > hi {
			// The match spans this row's break but none of its text, which a row of
			// nothing between two others produces.
			lo, hi = 0, 0
		}
		span := len(m.spans)
		m.spans = append(m.spans, Span{})
		m.request(columnRequest{row: i, at: lo, roundUp: lo == hi, span: span})
		m.request(columnRequest{row: i, at: hi, roundUp: true, span: span, end: true})
	}
	if len(m.spans) == before {
		// A real match can live entirely in whitespace consumed by wrapping.
		m.spans = append(m.spans, Span{Col: max(m.rows[first].Offset, 0)})
	}
	m.ranges = append(m.ranges, spanRange{row: first, first: before, last: len(m.spans)})
}

func (m *matcher) request(r columnRequest) {
	if len(m.requests) > 0 && m.requests[0].row != r.row {
		m.resolve()
	}
	m.requests = append(m.requests, r)
}

func (m *matcher) resolve() {
	if len(m.requests) > 0 {
		resolveRowColumns(m.rows[m.requests[0].row], m.requests, m.spans)
		m.requests = m.requests[:0]
	}
}

// resolveRowColumns answers one row's requests in offset order. An offset inside
// a grapheme reports the cluster's left edge unless it rounds up, so distinct rune
// matches in one displayed cell each cover the whole cell.
func resolveRowColumns(row text.Row, requests []columnRequest, spans []Span) {
	answer := func(r columnRequest, column int) {
		span := &spans[r.span]
		if !r.end {
			span.Col = column
			return
		}
		span.Col = max(layout.Translate(row.Offset, span.Col), 0)
		span.Width = max(layout.Translate(row.Offset, column), 0) - span.Col
	}
	right := 0
	for cluster := range row.Content.Clusters() {
		if len(requests) == 0 {
			return
		}
		left := right
		right = text.Advance(cluster.Text, left)
		for ; len(requests) > 0 && requests[0].at < cluster.To; requests = requests[1:] {
			r := requests[0]
			column := left
			if r.roundUp && r.at > cluster.From {
				column = right
			}
			answer(r, column)
		}
	}
	for _, r := range requests {
		answer(r, right)
	}
}

func (c searchCorpus) rowEnd(row int) int {
	if row+1 < len(c.rows) {
		return c.starts[row+1] - len(c.rows[row+1].Separator())
	}
	return len(c.text)
}
