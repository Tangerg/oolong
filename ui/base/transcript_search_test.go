package base_test

import (
	"context"
	"errors"
	"image"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestTranscriptSearchWindowIncludesEveryEarlierOverlappingMatch(t *testing.T) {
	transcript := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, transcript, &plain{lines: 6})
	root := transcriptScene(t, transcript)
	transcript.Scroll().ToTop()
	transcriptCommit(t, root, 20, 3, 1)
	layout := transcript.Layout()
	matches := []base.Match{
		{Row: 0, Spans: []base.Span{{Width: 1}, {Width: 1}, {Width: 1}, {Width: 1}, {Width: 1}}},
		{Row: 1, Spans: []base.Span{{Col: 2, Width: 1}}},
		{Row: 2, Spans: []base.Span{{Col: 4, Width: 1}, {Col: 4, Width: 1}, {Col: 4, Width: 1}}},
		{Row: 5, Spans: []base.Span{{Col: 6, Width: 1}}},
	}
	testcheck.NoError(t, transcript.SetMatches(layout, matches))
	if !transcript.SelectMatch(3) || transcript.CurrentMatch(layout) != 3 || transcript.MatchCount(layout) != len(matches) {
		t.Fatal("failed to select a match in the retained projection")
	}
	transcriptCommit(t, root, 20, 3, 2)
	if transcript.Scroll().Offset() != 0 || !layout.SameProjection(transcript.Layout()) {
		t.Fatal("retaining a search selection moved the reading position or changed the projection")
	}
	if !transcript.RevealMatch(2) {
		t.Fatal("overlapping match was not revealable")
	}
	var indices []int
	var rects []image.Rectangle
	for index, rect := range transcript.MatchesIn(layout, 4, 5) {
		indices = append(indices, index)
		rects = append(rects, rect)
	}
	if !slices.Equal(indices, []int{0, 2}) || !slices.Equal(rects, []image.Rectangle{image.Rect(0, 4, 1, 5), image.Rect(4, 4, 5, 5)}) {
		t.Fatalf("overlapping results at row 4 = %v %v", indices, rects)
	}
	if transcript.CurrentMatch(layout) != 2 {
		t.Fatal("window projection changed the selected match identity")
	}
	matches[0].Spans[0].Width = 9
	exported := transcript.Matches()
	if exported[0].Spans[0].Width != 1 {
		t.Fatal("a later edit to the caller's matches changed the accepted snapshot")
	}
	for _, match := range exported {
		if cap(match.Spans) != len(match.Spans) {
			t.Fatal("a span slice exposes a neighboring occurrence")
		}
	}
	exported[0].Spans[0].Width = 7
	exported[1].Row = 0
	if again := transcript.Matches(); again[0].Spans[0].Width != 1 || again[1].Row != 1 {
		t.Fatal("a later edit to returned matches changed the accepted snapshot")
	}
}

func TestTranscriptRejectsInvalidSearchMatchesBeforePublication(t *testing.T) {
	for _, test := range []struct {
		name    string
		matches []base.Match
	}{
		{name: "unsorted", matches: []base.Match{{Row: 2, Spans: []base.Span{{Width: 1}}}, {Row: 1, Spans: []base.Span{{Width: 1}}}}},
		{name: "negative row", matches: []base.Match{{Row: -1, Spans: []base.Span{{Width: 1}}}}},
		{name: "row after content", matches: []base.Match{{Row: 3, Spans: []base.Span{{Width: 1}}}}},
		{name: "span after content", matches: []base.Match{{Row: 2, Spans: []base.Span{{Width: 1}, {Width: 1}}}}},
		{name: "no spans", matches: []base.Match{{Row: 1}}},
		{name: "negative column", matches: []base.Match{{Row: 1, Spans: []base.Span{{Col: -1, Width: 1}}}}},
		{name: "negative width", matches: []base.Match{{Row: 1, Spans: []base.Span{{Width: -1}}}}},
		{name: "column overflow", matches: []base.Match{{Row: 1, Spans: []base.Span{{Col: math.MaxInt, Width: 1}}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			transcript := transcriptModel(t, base.TranscriptConfig{})
			transcriptAdd(t, transcript, &plain{lines: 3})
			root := transcriptScene(t, transcript)
			transcriptCommit(t, root, 20, 2, 1)
			layout := transcript.Layout()
			previous := []base.Match{{Row: 1, Spans: []base.Span{{Col: 2, Width: 1}}}}
			testcheck.NoError(t, transcript.SetMatches(layout, previous))
			transcript.RevealMatch(0)
			changed := root.Changes()
			if err := transcript.SetMatches(layout, test.matches); !errors.Is(err, base.ErrInvalidMatches) {
				t.Fatalf("invalid result error = %v, want ErrInvalidMatches", err)
			}
			if !reflect.DeepEqual(transcript.Matches(), previous) || transcript.CurrentMatch(layout) != 0 {
				t.Fatal("rejected result replaced the previously published search state")
			}
			select {
			case <-changed:
				t.Fatal("rejected result published a scene change")
			default:
			}
		})
	}
}

func TestTranscriptSearchRejectsLateLimitAndFollowsTheSelectedOccurrence(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	item := transcriptAdd(t, m, transcriptBody(strings.Repeat("x", 10_001)))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 80, 4, 1)
	var s base.TranscriptSearch
	s.Find(m, "x")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var updates []base.SearchUpdate
	calls := 0
	err := s.Watch(ctx, base.SearchWatch{
		Dispatch: func(ctx context.Context, fn func() error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			calls++
			if calls == 2 {
				testcheck.NoError(t, m.Replace(item.ID(), transcriptBody("first x\nsecond x")))
				transcriptCommit(t, root, 32, 2, 2)
			}
			if calls == 5 {
				transcriptCommit(t, root, 6, 2, 3)
			}
			return fn()
		},
		Changes: root.Changes, Content: func() *base.Transcript { return m },
		Updated: func(update base.SearchUpdate) {
			updates = append(updates, update)
			if update.Err != nil || update.Count != 2 || update.Query != s.Query() {
				t.Fatalf("late result %+v", update)
			}
			if update.Initial {
				if !s.Step(m, -1) {
					t.Fatal("could not wrap search")
				}
				return
			}
			cancel()
		},
	})
	if !errors.Is(err, context.Canceled) || len(updates) != 2 || m.CurrentMatch(m.Layout()) != 1 {
		t.Fatalf("updates=%+v, current=%d, err=%v", updates, m.CurrentMatch(m.Layout()), err)
	}
	s.Find(m, "")
	if s.Step(m, 1) {
		t.Fatal("cleared matches remained navigable")
	}
}

func dispatchSearch(ctx context.Context, fn func() error) error {
	if err := context.Cause(ctx); err != nil {
		return err
	}
	return fn()
}

func TestTranscriptSearchPreservesDistinctHitsInOneCell(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, transcriptBody("before e\u0301\u0301 after"))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 24, 3, 1)
	var s base.TranscriptSearch
	s.Find(m, "\u0301")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := s.Watch(ctx, base.SearchWatch{
		Dispatch: dispatchSearch, Changes: root.Changes, Content: func() *base.Transcript { return m },
		Updated: func(update base.SearchUpdate) {
			matches := m.Matches()
			if update.Err != nil || len(matches) != 2 || !reflect.DeepEqual(matches[0], matches[1]) {
				t.Fatalf("matches in one cell = %v (%v), want two that are equal", matches, update.Err)
			}
			if !update.Initial {
				cancel()
				return
			}
			if !s.Step(m, 1) {
				t.Fatal("second occurrence unavailable")
			}
			transcriptCommit(t, root, 7, 3, 2)
		},
	})
	if !errors.Is(err, context.Canceled) || m.CurrentMatch(m.Layout()) != 1 {
		t.Fatalf("after reflow current=%d, want second occurrence, error=%v", m.CurrentMatch(m.Layout()), err)
	}
}

func TestTranscriptSearchSkipsUnprojectedRowsWhenMatchingCopiedText(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, transcriptBody("a"))
	transcriptAdd(t, m, &plain{lines: 2})
	transcriptAdd(t, m, transcriptBody("b"))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 8, 4, 1)
	var s base.TranscriptSearch
	s.Find(m, m.Layout().Text())
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := s.Watch(ctx, base.SearchWatch{
		Dispatch: dispatchSearch, Changes: root.Changes, Content: func() *base.Transcript { return m },
		Updated: func(update base.SearchUpdate) {
			cancel()
			testcheck.NoError(t, update.Err)
		},
	})
	want := []base.Match{{Spans: []base.Span{{Width: 1}, {}, {}, {Width: 1}}}}
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(m.Matches(), want) {
		t.Fatalf("search for %q = %v, want %v, err=%v", s.Query(), m.Matches(), want, err)
	}
}

func TestTranscriptSearchRechecksBlockSeparatorsAndShorterPrefixes(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, transcriptBody("one"))
	middle := transcriptAdd(t, m, &plain{lines: 1})
	last := transcriptAdd(t, m, transcriptBody("two"))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 10, 3, 1)
	var search base.TranscriptSearch
	search.Find(m, "one\ntwo")
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	var updates uint64
	err := search.Watch(ctx, base.SearchWatch{
		Dispatch: dispatchSearch, Changes: root.Changes, Content: func() *base.Transcript { return m },
		Updated: func(u base.SearchUpdate) {
			testcheck.NoError(t, u.Err)
			updates++
			want := []string{"one\ntwo", "one\n\ntwo", "one\ntwo", "one\ntw"}[updates-1]
			if got := m.Layout().Text(); got != want || u.Count != strings.Count(want, u.Query) {
				t.Fatalf("copy=%q, hits=%d, want matches in %q", got, u.Count, want)
			}
			switch updates {
			case 1:
				testcheck.NoError(t, m.Replace(middle.ID(), transcriptBody("")))
			case 2:
				testcheck.NoError(t, m.Replace(middle.ID(), &plain{lines: 1}))
			case 3:
				testcheck.NoError(t, m.Replace(last.ID(), transcriptBody("tw")))
			default:
				stop()
				return
			}
			transcriptCommit(t, root, 10, 3, updates+1)
		},
	})
	if !errors.Is(err, context.Canceled) || updates != 4 {
		t.Fatalf("updates=%d err=%v", updates, err)
	}
}

func TestTranscriptSearchReprojectsWrapsAndRescansClips(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	item := transcriptAdd(t, m, transcriptBody("one hit"))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 10, 3, 1)
	var search base.TranscriptSearch
	search.Find(m, "hit")
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	var updates int
	err := search.Watch(ctx, base.SearchWatch{
		Dispatch: dispatchSearch, Changes: root.Changes, Content: func() *base.Transcript { return m },
		Updated: func(u base.SearchUpdate) {
			testcheck.NoError(t, u.Err)
			updates++
			switch updates {
			case 1:
				transcriptCommit(t, root, 4, 3, 2)
			case 2:
				want := []base.Match{{Row: 1, Spans: []base.Span{{Width: 3}}}}
				if got := m.Matches(); !reflect.DeepEqual(got, want) {
					t.Fatalf("after wrapping got %v, want %v", got, want)
				}
				clipped := text.NewBlock(text.BlockConfig{Lines: []text.Line{{{Text: "one hit"}}}})
				testcheck.NoError(t, m.Replace(item.ID(), clipped))
				transcriptCommit(t, root, 4, 3, 3)
			case 3:
				if u.Count != 0 {
					t.Fatal("clipped text was still searchable")
				}
				transcriptCommit(t, root, 10, 3, 4)
			case 4:
				stop()
				if u.Count != 1 || m.Matches()[0].Spans[0].Col != 4 {
					t.Fatal("a miss survived a width change that exposed the hit")
				}
			}
		},
	})
	if !errors.Is(err, context.Canceled) || updates != 4 {
		t.Fatalf("updates=%d err=%v", updates, err)
	}
}

func TestTranscriptSearchKeepsStepsAcrossReflow(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, transcriptBody("first hit\nsecond hit\nthird hit\nfourth hit"))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 16, 2, 1)
	var s base.TranscriptSearch
	s.Find(m, "hit")
	if !s.Pending(m.Layout()) {
		t.Fatal("new query reported a finished scan")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := s.Watch(ctx, base.SearchWatch{
		Dispatch: dispatchSearch, Changes: root.Changes, Content: func() *base.Transcript { return m },
		Updated: func(update base.SearchUpdate) {
			if s.Pending(m.Layout()) {
				t.Fatal("accepted result is still pending")
			}
			if !update.Initial {
				cancel()
				return
			}
			if !s.Step(m, 1) {
				t.Fatal("could not select the second hit")
			}
			transcriptCommit(t, root, 6, 2, 2)
			if !s.Pending(m.Layout()) {
				t.Fatal("reflow reported zero matches before the new scan")
			}
			for _, delta := range []int{1, 1, -1} {
				if !s.Step(m, delta) {
					t.Errorf("lost step %d while reflow was pending", delta)
				}
			}
		},
	})
	if !errors.Is(err, context.Canceled) || m.CurrentMatch(m.Layout()) != 2 {
		t.Fatalf("after reflow current=%d, want third hit, error=%v", m.CurrentMatch(m.Layout()), err)
	}
}

func TestTranscriptSearchDropsPendingStepsOnEmptyResultOrNewQuery(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, transcriptBody("old"))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 16, 2, 1)
	var s base.TranscriptSearch
	s.Find(m, "new")
	if !s.Step(m, 1) {
		t.Fatal("lost step before first scan")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := s.Watch(ctx, base.SearchWatch{
		Dispatch: dispatchSearch, Changes: root.Changes, Content: func() *base.Transcript { return m },
		Updated: func(update base.SearchUpdate) {
			if update.Err != nil || s.Pending(m.Layout()) {
				t.Fatalf("unsettled scan %+v", update)
			}
			switch {
			case update.Count == 0:
				if s.Step(m, 1) {
					t.Fatal("accepted navigation after a completed empty scan")
				}
				transcriptAdd(t, m, transcriptBody("first new hit\nsecond new hit"))
				transcriptCommit(t, root, 16, 2, 2)
			case !update.Initial:
				if m.CurrentMatch(m.Layout()) != 0 {
					t.Fatal("step for an empty result moved a later hit")
				}
				s.Find(m, "old")
				s.Step(m, 1)
				s.Find(m, "new")
			default:
				cancel()
			}
		},
	})
	if !errors.Is(err, context.Canceled) || m.CurrentMatch(m.Layout()) != 0 {
		t.Fatalf("new query inherited old movement, current=%d, err=%v", m.CurrentMatch(m.Layout()), err)
	}
}

func TestRevealedMatchSurvivesViewportShrinkUntilManualScroll(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, m, transcriptBody("begin\nabcdefghij\nklmnopqrst\nuvwxyz0123\n456789abcd\nneedle\nend"))
	root := transcriptScene(t, m)
	m.Scroll().ToTop()
	transcriptCommit(t, root, 12, 4, 1)
	layout := m.Layout()
	testcheck.NoError(t, m.SetMatches(layout, []base.Match{{Row: 5, Spans: []base.Span{{Width: 6}}}}))
	if !m.RevealMatch(0) {
		t.Fatal("could not reveal match")
	}
	for i, size := range [][2]int{{12, 4}, {12, 2}, {6, 2}} {
		width, height := size[0], size[1]
		frame := transcriptCommit(t, root, width, height, uint64(i+2))
		if got := rowText(frame.View(), height-1); got != "needle" {
			t.Errorf("%dx%d last row %q, want needle", width, height, got)
		}
	}
	m.Scroll().ToTop()
	frame := transcriptCommit(t, root, 12, 1, 5)
	if got := rowText(frame.View(), 0); got != "begin" {
		t.Fatalf("resize undid manual scroll, first row %q", got)
	}
}

func TestASearchReturnsToItsMatchUntilThatTextChanges(t *testing.T) {
	filler := strings.Repeat("filler\n", 6) + "filler"
	for _, test := range []struct {
		name   string
		change func(m *base.Transcript, match, after base.BlockID)
		width  int
		shown  bool
	}{
		{"another width", func(*base.Transcript, base.BlockID, base.BlockID) {}, 4, true},
		{"other text", func(m *base.Transcript, match, _ base.BlockID) {
			testcheck.NoError(t, m.Replace(match, transcriptBody("a\nb\nneedle")))
		}, 20, false},
		{"no text", func(m *base.Transcript, _, after base.BlockID) { m.DiscardBefore(after) }, 20, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := transcriptModel(t, base.TranscriptConfig{})
			transcriptAdd(t, m, transcriptBody(filler))
			match := transcriptAdd(t, m, text.NewBlock(text.BlockConfig{Lines: []text.Line{{{Text: "needles"}}}})).ID()
			after := transcriptAdd(t, m, transcriptBody(filler+"\nneedle")).ID()
			m.Scroll().ToTop()
			root := transcriptScene(t, m)
			sequence := uint64(0)
			shows := func(width int) bool {
				sequence++
				view := transcriptCommit(t, root, width, 2, sequence).View()
				return strings.Contains(rowText(view, 0)+rowText(view, 1), "need")
			}
			shows(20)
			var search base.TranscriptSearch
			search.Find(m, "need")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			err := search.Watch(ctx, base.SearchWatch{
				Dispatch: dispatchSearch, Changes: root.Changes, Content: func() *base.Transcript { return m },
				Updated: func(update base.SearchUpdate) {
					if !update.Initial {
						cancel()
						return
					}
					if !shows(20) {
						t.Fatal("the search did not show its match")
					}
					test.change(m, match, after)
					if shows(test.width) {
						t.Fatal("the match is in view without the scan")
					}
				},
			})
			if shown := shows(test.width); !errors.Is(err, context.Canceled) || shown != test.shown {
				t.Fatalf("the next scan shows the match: %t, want %t; %v", shown, test.shown, err)
			}
		})
	}
}

func TestSearchRestoresLogicalOccurrenceAfterPrepend(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	item := transcriptAdd(t, m, transcriptBody("x\nx"))
	root := transcriptScene(t, m)
	transcriptCommit(t, root, 8, 1, 1)
	var s base.TranscriptSearch
	s.Find(m, "x")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := s.Watch(ctx, base.SearchWatch{
		Dispatch: dispatchSearch,
		Content:  func() *base.Transcript { return m }, Changes: func() <-chan struct{} { return root.Changes() },
		Updated: func(update base.SearchUpdate) {
			if !update.Initial {
				cancel()
				return
			}
			if !s.Step(m, 1) {
				t.Fatal("second occurrence unavailable")
			}
			state := s.Capture(m)
			m = transcriptModel(t, base.TranscriptConfig{})
			transcriptAdd(t, m, transcriptBody("x"))
			target := transcriptAdd(t, m, transcriptBody("x\nx"))
			root = transcriptScene(t, m)
			transcriptCommit(t, root, 6, 1, 2)
			if m.ItemAt(1) != target || m.Item(target.ID()) != target || m.BlockIndex(target.ID()) != 1 || m.ItemAt(2) != nil || m.BlockIndex(0) != -1 {
				t.Fatal("block lookup")
			}
			if !s.Restore(m, state, map[base.BlockID]base.BlockID{item.ID(): target.ID()}) {
				t.Fatal("mapped viewport lost")
			}
		},
	})
	if !errors.Is(err, context.Canceled) || m.CurrentMatch(m.Layout()) != 2 {
		t.Fatalf("restored occurrence=%d, error=%v", m.CurrentMatch(m.Layout()), err)
	}
}
