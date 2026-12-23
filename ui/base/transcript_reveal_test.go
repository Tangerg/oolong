package base_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

const revealedItem = 15

// revealTranscript is a page of items long enough to leave most of them out of view.
func revealTranscript(t *testing.T) (*base.Transcript, *scene.Root, []base.BlockID) {
	t.Helper()
	m := transcriptModel(t, base.TranscriptConfig{})
	ids := make([]base.BlockID, 30)
	for i := range ids {
		ids[i] = transcriptAdd(t, m, transcriptBody(fmt.Sprintf("item%02d %s", i, strings.Repeat("word ", 6)))).ID()
	}
	root := transcriptScene(t, m)
	m.Scroll().ToTop()
	transcriptCommit(t, root, 40, 6, 1)
	return m, root, ids
}

// A request names an item, not the rows it had when it was made. Whatever moves those
// rows before the next frame, the item is what that frame shows.
func TestARevealedBlockIsShownWhateverMovesItsRows(t *testing.T) {
	grown := strings.TrimSuffix(strings.Repeat("grown\n", 20), "\n")
	for _, test := range []struct {
		name  string
		width int
		move  func(*testing.T, *base.Transcript, []base.BlockID)
	}{
		{name: "nothing", width: 40},
		{name: "a narrower window", width: 10},
		{name: "an item above grows", width: 40, move: func(t *testing.T, m *base.Transcript, ids []base.BlockID) {
			t.Helper()
			testcheck.NoError(t, m.Replace(ids[0], transcriptBody(grown)))
		}},
		{name: "items above are released", width: 40, move: func(_ *testing.T, m *base.Transcript, ids []base.BlockID) {
			m.DiscardBefore(ids[4])
		}},
		{name: "the item itself grows", width: 40, move: func(t *testing.T, m *base.Transcript, ids []base.BlockID) {
			t.Helper()
			testcheck.NoError(t, m.Replace(ids[revealedItem], transcriptBody("a\nb\nc")))
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			m, root, ids := revealTranscript(t)
			if !m.RevealBlock(ids[revealedItem]) {
				t.Fatal("a retained item was refused")
			}
			if test.move != nil {
				test.move(t, m, ids)
			}
			transcriptCommit(t, root, test.width, 6, 2)
			if first, last := m.Visible(); first > ids[revealedItem] || last < ids[revealedItem] {
				t.Fatalf("shows %d..%d, want %d among them", first, last, ids[revealedItem])
			}
		})
	}
}

func TestARevealBeforeTheFirstFrameDecidesWhatItShows(t *testing.T) {
	m := transcriptModel(t, base.TranscriptConfig{})
	target := transcriptAdd(t, m, transcriptBody("first")).ID()
	transcriptAdd(t, m, transcriptBody("a\nb\nc\nd"))
	if !m.RevealBlock(target) || m.RevealBlock(target+5) {
		t.Fatal("reveal refused a retained item or accepted an unknown one")
	}
	surface := transcriptCommit(t, transcriptScene(t, m), 12, 2, 1)
	if got := rowText(surface.View(), 0); got != "first" {
		t.Fatalf("first frame starts at %q", got)
	}
}

// Several commands can arrive between two frames. Each acts on where the one before it
// leads, although no frame has shown that yet.
func TestScrollingContinuesFromAnUnshownReveal(t *testing.T) {
	m, root, ids := revealTranscript(t)
	m.RevealBlock(ids[revealedItem])
	m.Scroll().ToTop()
	m.RevealBlock(ids[revealedItem])
	m.Scroll().By(-1)
	surface := transcriptCommit(t, root, 40, 6, 2)
	if got, want := rowText(surface.View(), 5), "item14"+strings.Repeat(" word", 6); got != want {
		t.Fatalf("last row %q, want %q", got, want)
	}
}

// Showing an item that a reflow leaves in view must not move the reader off the text
// they were at.
func TestARevealedBlockInViewKeepsTheReaderAcrossReflow(t *testing.T) {
	m, root, ids := revealTranscript(t)
	m.Scroll().By(20)
	transcriptCommit(t, root, 40, 6, 2)
	first, _ := m.Visible()
	m.RevealBlock(first)
	surface := transcriptCommit(t, root, 12, 6, 3)
	if got, want := rowText(surface.View(), 0), fmt.Sprintf("item%02d word", first-ids[0]); got != want {
		t.Fatalf("reflow moved the reader to %q, want %q", got, want)
	}
}

func TestRevealingAReleasedBlockShowsTheOldestLeft(t *testing.T) {
	m, root, ids := revealTranscript(t)
	m.Scroll().ToBottom()
	transcriptCommit(t, root, 40, 6, 2)
	m.RevealBlock(ids[3])
	m.DiscardBefore(ids[8])
	transcriptCommit(t, root, 40, 6, 3)
	if first, _ := m.Visible(); first != ids[8] {
		t.Fatalf("shows from %d, want the oldest item %d", first, ids[8])
	}
}

func TestARevealedMatchStaysInViewWhileOtherItemsChange(t *testing.T) {
	m, root, ids := revealTranscript(t)
	source := m.Layout()
	top, _, _ := source.Extent(ids[revealedItem])
	testcheck.NoError(t, m.SetMatches(source, []base.Match{{Row: top, Spans: []base.Span{{Width: 6}}}}))
	if !m.RevealMatch(0) {
		t.Fatal("could not reveal the match")
	}
	transcriptCommit(t, root, 40, 6, 2)
	first, last := m.Visible()
	if last != ids[revealedItem] || first == last {
		t.Fatalf("setup shows %d..%d, want the match at the bottom", first, last)
	}
	testcheck.NoError(t, m.Replace(first, transcriptBody("a\nb\nc\nd\ne\nf\ng\nh")))
	transcriptCommit(t, root, 40, 6, 3)
	if _, last = m.Visible(); last != ids[revealedItem] {
		t.Fatalf("an item above grew and pushed the match out of view: last item is %d", last)
	}
	testcheck.NoError(t, m.Replace(ids[revealedItem], transcriptBody("other")))
	transcriptCommit(t, root, 40, 6, 4)
	before := m.Scroll().Offset()
	testcheck.NoError(t, m.Replace(ids[revealedItem-1], transcriptBody("a\nb\nc\nd\ne\nf\ng\nh")))
	transcriptCommit(t, root, 40, 6, 5)
	if got := m.Scroll().Offset(); got != before {
		t.Fatalf("text that is gone still moved the view from %d to %d", before, got)
	}
}
