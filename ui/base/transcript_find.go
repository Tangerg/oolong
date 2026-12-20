package base

import (
	"context"
	"errors"
	"math"
)

// TranscriptSearch tracks a query across reflow and transcript replacement.
// The zero value is ready. Use one Watch worker and call the other methods
// on the UI owner. The transcript remains the sole owner of visible matches.
type TranscriptSearch struct {
	searchCursor
	change  chan struct{}
	cancel  context.CancelFunc
	scanned transcriptLayoutKey
}

type searchCursor struct {
	query   string
	point   TextPoint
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
		s.cancel = nil
	}
	if s.change != nil {
		close(s.change)
		s.change = nil
	}
	s.searchCursor = searchCursor{query: query, initial: true}
	s.scanned = transcriptLayoutKey{}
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
	s.point = TextPoint{}
	if target := targets[state.point.Content]; target != 0 {
		s.point = TextPoint{Content: target, Position: state.point.Position}
	}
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
	s.remember(layout, t.search.matches[i], i)
	return true
}

func steppedMatch(index, delta, count int) int {
	i := (index + delta%count) % count
	if i < 0 {
		i += count
	}
	return i
}

func (s *TranscriptSearch) remember(l TranscriptLayout, m Match, index int) {
	s.index = index
	s.point = m.startPoint(l)
}

func (s *TranscriptSearch) preferred(l TranscriptLayout, matches []Match) int {
	point := s.point
	if point.identity == nil && point.Content != 0 {
		if block, ok := l.placed(point.Content); ok && block.mapping != nil {
			point = l.point(block, point.Position)
		}
	}
	if at, ok := l.Caret(point); ok {
		for i, m := range matches {
			if m.Row == at.Row && m.Spans[0].Col == at.Col {
				return i
			}
		}
	}
	return min(s.index, len(matches)-1)
}

type transcriptScan struct {
	layout TranscriptLayout
	query  string
	change chan struct{}
}

func (s *TranscriptSearch) admit(cfg SearchWatch, scan transcriptScan, result Result, err error) error {
	t := cfg.Content()
	if s.change != scan.change || t == nil || t.closed {
		return nil
	}
	reveal := s.initial || s.hasStep || t.revealingMatch()
	if e := t.SetMatches(scan.layout, result.Matches); e != nil {
		if errors.Is(e, ErrStaleMatches) {
			return nil
		}
		return e
	}
	initial, steps := s.initial, s.steps
	s.scanned = scan.layout.key
	s.initial, s.hasStep, s.steps = false, false, 0
	if len(result.Matches) > 0 {
		i := steppedMatch(s.preferred(scan.layout, result.Matches), steps, len(result.Matches))
		s.remember(scan.layout, result.Matches[i], i)
		if reveal {
			t.RevealMatch(i)
		} else {
			t.SelectMatch(i)
		}
	}
	if cfg.Updated != nil {
		cfg.Updated(SearchUpdate{Query: scan.query, Count: len(result.Matches), Initial: initial, Err: err})
	}
	return nil
}

// Watch scans off the owner until cancellation or dispatch failure. It holds
// at most one projection for a scan. Neither obsolete hits nor obsolete errors
// reach Updated. Cancel the context when the event loop stops.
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
		changes = cfg.Changes()
		t := cfg.Content()
		if t == nil || t.closed {
			return nil
		}
		l := t.Layout()
		if l.Width() == 0 || !s.Pending(l) || l.key.revision != t.revision {
			return nil
		}
		scan = transcriptScan{layout: l, query: s.query, change: s.change}
		s.cancel = cancel
		return nil
	})
	if err != nil {
		return err
	}
	if scan.change != nil {
		l := scan.layout
		result, scanErr := Scan(work, ScanConfig{Query: scan.query, Rows: l.Rows(l.StartRow(), l.Height()), StartRow: l.StartRow()})
		return cfg.Dispatch(ctx, func() error { return s.admit(cfg, scan, result, scanErr) })
	}
	select {
	case <-changes:
	case <-queryChanged:
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	return nil
}
