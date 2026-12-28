package base

import (
	"context"
	"math"
	"sort"
)

// TranscriptSearch keeps a query while the transcript changes, wraps differently or is
// replaced. Run one [TranscriptSearch.Watch] and call the other methods on the UI
// goroutine. The zero value is ready to use.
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

// SearchWatch connects a search to the event loop. Dispatch runs the function on the UI
// goroutine, waits for it, and should not cause a frame by itself. Changes returns a
// channel that reports the next change of the scene. Content returns the current
// transcript, which may be another one each time.
type SearchWatch struct {
	Dispatch func(context.Context, func() error) error
	Changes  func() <-chan struct{}
	Content  func() *Transcript
	Updated  func(SearchUpdate)
}

// SearchUpdate is a result for the text now shown. Initial marks the first one since
// [TranscriptSearch.Find], which may also be an error.
type SearchUpdate struct {
	Query   string
	Count   int
	Initial bool
	Err     error
}

func (s *TranscriptSearch) Query() string { return s.query }

// Pending reports whether the query still waits for its results in layout. A scan without
// matches or with an error counts as finished.
func (s *TranscriptSearch) Pending(layout TranscriptLayout) bool {
	// A step can still be waiting when the width returns to the one scanned last.
	return s.query != "" && (s.hasStep || layout.Width() == 0 || s.scanned != layout.key)
}

// Find starts a new search, also for the same query. An empty query ends the search and
// removes the highlights.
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

// ReadingState is the reading position and the search of a transcript, for
// [TranscriptSearch.Restore] in another one. It does not keep the transcript alive.
type ReadingState struct {
	anchor   ReadingAnchor
	anchored bool
	searchCursor
}

// Capture returns the reading position and the search. Call it before t is replaced.
func (s *TranscriptSearch) Capture(t *Transcript) ReadingState {
	anchor, ok := t.ReadingAnchor()
	return ReadingState{anchor: anchor, anchored: ok, searchCursor: s.searchCursor}
}

// Restore continues reading and searching in t, where targets maps the old blocks to the
// new ones. It reports whether the reading position could be restored. A current match in a
// block without a target keeps its index.
func (s *TranscriptSearch) Restore(t *Transcript, state ReadingState, targets map[BlockID]BlockID) bool {
	s.Find(t, state.query)
	s.searchCursor = state.searchCursor
	s.block = targets[state.block]
	return state.anchored && t.RestoreReading(state.anchor, targets[state.anchor.Point.Content])
}

// Step moves by delta matches, wrapping around, and scrolls there. A zero delta shows the
// current match. While a scan is pending the steps are added up and taken when it ends.
// Step returns false if there are no matches or the sum would overflow.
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

// remember keeps the match as the n-th of its block, because several matches can share a
// cell and one in a wrap gap has none. index is the fallback for a block that is gone.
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

// matches compares the text itself, because clipping can change it at one revision, and
// another width can leave it the same.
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
	reveal := s.initial || s.hasStep || t.holdsMatch()
	t.installMatches(result)
	initial, steps := s.initial, s.steps
	if s.scanned.transcript != nil && s.scanned.transcript != scan.layout.key.transcript {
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

// Watch scans on the calling goroutine until ctx is canceled or Dispatch fails, so it must
// not be called on the UI goroutine. An outdated result never reaches Updated.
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
