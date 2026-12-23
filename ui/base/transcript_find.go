package base

import (
	"context"
	"math"
	"sort"
)

// TranscriptSearch tracks a query across reflow and transcript replacement.
// The zero value is ready. Use one Watch worker and call the other methods
// on the UI owner. The transcript remains the sole owner of visible matches.
type TranscriptSearch struct {
	searchCursor
	change  chan struct{}
	cancel  context.CancelFunc
	scanned transcriptLayoutKey
	hits    searchHits
}

type searchCursor struct {
	query   string
	block   BlockID
	ordinal int
	index   int
	initial bool
	steps   int
	hasStep bool
}

// SearchWatch connects a single serial scanner to the owner's event loop.
// Dispatch must synchronously run the callback on the owner without causing
// an unconditional redraw. Changes observes the next scene transition.
// Content returns the current transcript, which may change between callbacks.
type SearchWatch struct {
	Dispatch func(context.Context, func() error) error
	Changes  func() <-chan struct{}
	Content  func() *Transcript
	Updated  func(SearchUpdate)
}

// SearchUpdate describes a result admitted against the current projection.
// Initial identifies the first result since Find, including a failed scan.
type SearchUpdate struct {
	Query   string
	Count   int
	Initial bool
	Err     error
}

func (s *TranscriptSearch) Query() string { return s.query }

// Pending reports whether the active query still needs results for layout.
// An admitted scan with no matches or an error is no longer pending.
func (s *TranscriptSearch) Pending(layout TranscriptLayout) bool {
	// A step is still owed if the viewport returns to the last scanned width.
	return s.query != "" && (s.hasStep || layout.Width() == 0 || s.scanned != layout.key)
}

// Find resets the cursor and revokes outstanding work, including for the
// same query. An empty query stops scanning and clears the highlights.
func (s *TranscriptSearch) Find(t *Transcript, query string) {
	t.assertMutable()
	if s.cancel != nil {
		s.cancel()
	}
	if s.change != nil {
		close(s.change)
	}
	*s = TranscriptSearch{query: query, initial: true}
	t.search = transcriptSearch{}
	t.element.Invalidate()
}

// ReadingState captures logical positions without retaining the document,
// scanner or subscription. Its zero value starts a new reading session.
type ReadingState struct {
	anchor   ReadingAnchor
	anchored bool
	searchCursor
}

// Capture saves reading and search intent before replacing t.
func (s *TranscriptSearch) Capture(t *Transcript) ReadingState {
	anchor, ok := t.ReadingAnchor()
	return ReadingState{anchor: anchor, anchored: ok, searchCursor: s.searchCursor}
}

// Restore maps the viewport and selected occurrence through the same block
// correspondence, without a second initial reveal. It reports whether scroll
// intent survived. An unmapped search occurrence retains its ordinal.
func (s *TranscriptSearch) Restore(t *Transcript, state ReadingState, targets map[BlockID]BlockID) bool {
	s.Find(t, state.query)
	s.searchCursor = state.searchCursor
	s.block = targets[state.block]
	return state.anchored && t.RestoreReading(state.anchor, targets[state.anchor.Point.Content])
}

// Step wraps around the matches and reveals the destination. While a scan is
// pending it accepts relative steps for that query, including zero to reveal
// the current occurrence. Find, a failed scan or an empty result clears them.
// It returns false for no results or a pending sum that cannot fit in an int.
func (s *TranscriptSearch) Step(t *Transcript, delta int) bool {
	layout := t.Layout()
	if s.Pending(layout) || s.query != "" && layout.key.revision != t.revision {
		t.assertMutable()
		if delta > 0 && s.steps > math.MaxInt-delta || delta < 0 && s.steps < math.MinInt-delta {
			return false
		}
		s.steps += delta
		s.hasStep = true
		return true
	}
	count := t.MatchCount(layout)
	if count == 0 {
		return false
	}
	i := steppedMatch(t.CurrentMatch(layout), delta, count)
	if !t.RevealMatch(i) {
		return false
	}
	s.remember(layout, t.search.matches, i)
	return true
}

func steppedMatch(index, delta, count int) int {
	i := (index + delta%count) % count
	if i < 0 {
		i += count
	}
	return i
}

// A cell can contain multiple occurrences, and a wrap gap can contain
// matches with no cells at all. Reflow preserves their order within a
// block. The overall index is the fallback when that block disappears.
func (s *TranscriptSearch) remember(l TranscriptLayout, matches []Match, index int) {
	s.index = index
	s.block, _, _ = l.At(matches[index].Row)
	block, _ := l.placed(s.block)
	s.ordinal = index - firstMatchAt(matches, block.top)
}

func firstMatchAt(matches []Match, row int) int {
	return sort.Search(len(matches), func(i int) bool { return matches[i].Row >= row })
}

func (s *TranscriptSearch) preferred(l TranscriptLayout, matches []Match) int {
	if block, ok := l.placed(s.block); ok {
		i := firstMatchAt(matches, block.top) + s.ordinal
		if i < len(matches) && matches[i].Row < block.top+block.height {
			return i
		}
	}
	return min(s.index, len(matches)-1)
}

type transcriptScan struct {
	layout TranscriptLayout
	query  string
	change chan struct{}
	hits   searchHits
}

// Clipping can change the searchable bytes even at the same revision.
// Conversely, a width or renderer change can leave those bytes identical.
func (scan *transcriptScan) matches(ctx context.Context) ([]Match, error) {
	if !scan.layout.sameText(scan.hits.body) {
		scan.hits = searchHits{}
		find, err := compile(scan.query, false)
		if err != nil {
			return nil, err
		}
		body := scan.layout.Text()
		found, err := findLocations(ctx, find, body, defaultSearchMatches)
		if err != nil {
			return nil, err
		}
		scan.hits = searchHits{body: body, locations: found}
	}
	if len(scan.hits.locations) == 0 {
		return nil, context.Cause(ctx)
	}
	return scan.hits.project(ctx, scan.layout.searchRows)
}

func (l TranscriptLayout) searchRows(yield func(searchRow) bool) {
	for _, b := range l.from(l.first) {
		if b.mapping == nil {
			continue
		}
		rows := b.mapping.rows
		for i, row := range rows.From(0) {
			if !yield(searchRow{Row: row.Row, number: b.top + i, continues: i+1 < rows.Len() && rows.At(i+1).Joined}) {
				return
			}
		}
	}
}

func (s *TranscriptSearch) admit(cfg SearchWatch, scan transcriptScan, result transcriptSearch, err error) {
	if s.change != scan.change {
		return
	}
	s.cancel = nil
	t := cfg.Content()
	if t == nil || t.closed || !t.acceptsMatches(scan.layout) {
		return
	}
	t.assertMutable()
	reveal := s.initial || s.hasStep || t.revealingMatch()
	t.installMatches(result)
	initial, steps := s.initial, s.steps
	if s.scanned.owner != nil && s.scanned.owner != scan.layout.key.owner {
		s.block = 0
	}
	s.scanned, s.hits = scan.layout.key, scan.hits
	s.initial, s.hasStep, s.steps = false, false, 0
	if len(result.matches) > 0 {
		i := steppedMatch(s.preferred(scan.layout, result.matches), steps, len(result.matches))
		s.remember(scan.layout, result.matches, i)
		if reveal {
			t.RevealMatch(i)
		} else {
			t.SelectMatch(i)
		}
	}
	if cfg.Updated != nil {
		cfg.Updated(SearchUpdate{Query: scan.query, Count: len(result.matches), Initial: initial, Err: err})
	}
}

// Watch scans off the owner until cancellation or dispatch failure. It holds
// at most one projection for a scan. Until the next Find, the most recent
// successful search may reuse its text and byte ranges across layouts.
// Obsolete results and errors cannot reach Updated. Cancel the context
// when the event loop stops.
func (s *TranscriptSearch) Watch(ctx context.Context, cfg SearchWatch) error {
	for {
		if err := s.watchOnce(ctx, cfg); err != nil {
			return err
		}
	}
}

func (s *TranscriptSearch) watchOnce(ctx context.Context, cfg SearchWatch) error {
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	var changes, queryChanged <-chan struct{}
	var scan transcriptScan
	err := cfg.Dispatch(ctx, func() error {
		if s.change == nil {
			s.change = make(chan struct{})
		}
		queryChanged = s.change
		if s.query == "" {
			return nil
		}
		if t := cfg.Content(); t != nil && !t.closed {
			l := t.Layout()
			if l.Width() > 0 && l.key.revision == t.revision && s.Pending(l) {
				scan = transcriptScan{layout: l, query: s.query, change: s.change, hits: s.hits}
				s.cancel = cancel
				return nil
			}
		}
		changes = cfg.Changes()
		return nil
	})
	if err != nil {
		return err
	}
	if scan.change != nil {
		matches, scanErr := scan.matches(work)
		result := newTranscriptSearch(scan.layout, matches)
		return cfg.Dispatch(ctx, func() error {
			s.admit(cfg, scan, result, scanErr)
			return nil
		})
	}
	select {
	case <-changes:
	case <-queryChanged:
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	return nil
}
