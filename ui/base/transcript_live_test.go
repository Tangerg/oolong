package base_test

import (
	"image"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// liveTranscript shows two finished blocks and a last one that keeps changing.
type liveTranscript struct {
	*base.Transcript
	t                   *testing.T
	root                *scenetest.Scene
	first, second, last base.BlockID
	versions            int
	at                  time.Time
	gestures            []base.TranscriptGesture
}

func newLiveTranscript(t *testing.T) *liveTranscript {
	t.Helper()
	l := &liveTranscript{t: t, at: time.Now()}
	l.Transcript = transcriptModel(t, base.TranscriptConfig{Gesture: func(g base.TranscriptGesture) { l.gestures = append(l.gestures, g) }})
	l.first = transcriptAdd(t, l.Transcript, transcriptBody("alpha beta")).ID()
	l.second = transcriptAdd(t, l.Transcript, transcriptBody("gamma delta")).ID()
	l.last = transcriptAdd(t, l.Transcript, transcriptBody("live 0")).ID()
	l.root = scenetest.For(t).Mount(l.Transcript)
	l.draw()
	return l
}

func (l *liveTranscript) draw() { l.root.Draw(grid.NewSurface(20, 3).View()) }

func (l *liveTranscript) change(id base.BlockID) {
	l.t.Helper()
	l.versions++
	testcheck.NoError(l.t, l.Replace(id, transcriptBody("live "+strconv.Itoa(l.versions))))
}

// send makes the pointer arrive a moment after its last report.
func (l *liveTranscript) send(mouse input.Mouse) {
	l.at = l.at.Add(20 * time.Millisecond)
	mouse.At = l.at
	l.root.Handle(mouse)
}

func (l *liveTranscript) selected() string {
	l.t.Helper()
	text, err := l.Selection().Text(l.Layout())
	testcheck.NoError(l.t, err)
	return text
}

func TestATranscriptClickReachesTheBlockItWasAimedAt(t *testing.T) {
	for _, moment := range clickMoments {
		for _, test := range []struct {
			name    string
			row     int
			changed bool
		}{{"another block changes", 0, false}, {"the block changes", 2, true}} {
			t.Run(test.name+" "+moment, func(t *testing.T) {
				l := newLiveTranscript(t)
				want := base.TranscriptGesture{Kind: base.TranscriptClick, Block: l.ItemAt(test.row).ID(), Changed: test.changed}
				clickAt(l.root, image.Pt(3, test.row), moment, func() { l.change(l.last) }, l.draw)
				if len(l.gestures) != 1 || l.gestures[0] != want {
					t.Fatalf("the click was reported as %+v, want %+v", l.gestures, want)
				}
				if got, _ := l.Current(); got != want.Block || l.Selection().Active() {
					t.Fatalf("the click made %d current and left a selection: %t", got, l.Selection().Active())
				}
			})
		}
	}
}

func TestATranscriptClickStaysOnTheTextThatScrollsAway(t *testing.T) {
	l := newLiveTranscript(t)
	l.send(regionPress(3, 1))
	for range 2 {
		transcriptAdd(t, l.Transcript, transcriptBody("more"))
	}
	l.draw()
	if first, _ := l.Visible(); first != l.last {
		t.Fatalf("the transcript did not scroll past the pressed block: %d is on top", first)
	}
	l.send(regionDrag(3, 1))
	l.send(regionRelease(3, 1))
	if want := (base.TranscriptGesture{Kind: base.TranscriptClick, Block: l.second}); len(l.gestures) != 1 || l.gestures[0] != want {
		t.Fatalf("the click was reported as %+v, want %+v", l.gestures, want)
	}
	if l.Selection().Active() {
		t.Fatal("text that moved under a resting pointer was selected")
	}

	l.send(regionPress(3, 1))
	l.DiscardBefore(l.last + 2)
	l.send(regionRelease(3, 1))
	if len(l.gestures) != 1 {
		t.Fatalf("a click on a block that is gone was reported: %+v", l.gestures[1:])
	}
	if l.root.Handle(regionPress(3, 1)) {
		t.Fatal("a press on a block that is gone was taken")
	}
}

func TestATranscriptClickNeedsNoReportsOfItsMovement(t *testing.T) {
	for _, test := range []struct {
		name  string
		to    image.Point
		click bool
	}{
		{"along the row", image.Pt(8, 0), true},
		{"another row of the block", image.Pt(1, 1), false},
		{"another block", image.Pt(1, 2), false},
	} {
		var got []base.TranscriptGesture
		model := transcriptModel(t, base.TranscriptConfig{Gesture: func(g base.TranscriptGesture) { got = append(got, g) }})
		id := transcriptAdd(t, model, transcriptBody("alpha beta\ngamma")).ID()
		transcriptAdd(t, model, transcriptBody("delta"))
		root := transcriptScene(t, model)
		transcriptCommit(t, root, 20, 3, 1)
		root.Handle(regionPress(1, 0))
		root.Handle(regionRelease(test.to.X, test.to.Y))
		var want []base.TranscriptGesture
		if test.click {
			want = []base.TranscriptGesture{{Kind: base.TranscriptClick, Block: id}}
		}
		if !slices.Equal(got, want) || model.Selection().Active() {
			t.Errorf("a release elsewhere, on %s, was reported as %+v, want %+v", test.name, got, want)
		}
	}
}

func TestARunOfTranscriptClicksEndsOnlyWithItsOwnBlock(t *testing.T) {
	for _, test := range []struct {
		name       string
		row, drift int
		undrawn    bool
		want       []base.GestureKind
		selected   string
	}{
		{"another block changes", 0, 0, false, []base.GestureKind{base.TranscriptClick, base.TranscriptWord}, "alpha"},
		{"the pointer drifts to the next block", 0, 1, false, []base.GestureKind{base.TranscriptClick, base.TranscriptWord}, "gamma"},
		{"the block changes", 2, 0, false, []base.GestureKind{base.TranscriptClick, base.TranscriptClick}, ""},
		{"the block has changed and is not drawn yet", 2, 0, true, []base.GestureKind{base.TranscriptClick, base.TranscriptClick}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			l := newLiveTranscript(t)
			for _, row := range []int{test.row, test.row + test.drift} {
				l.send(regionPress(1, row))
				l.send(regionRelease(1, row))
				l.change(l.last)
				if !test.undrawn {
					l.draw()
				}
			}
			var got []base.GestureKind
			for _, gesture := range l.gestures {
				got = append(got, gesture.Kind)
			}
			if !slices.Equal(got, test.want) || l.selected() != test.selected {
				t.Fatalf("two clicks were reported as %v and selected %q, want %v and %q", got, l.selected(), test.want, test.selected)
			}
		})
	}
}

func TestATranscriptDragSelectsWhileAnotherBlockChanges(t *testing.T) {
	l := newLiveTranscript(t)
	l.send(regionPress(6, 0))
	for _, x := range []int{0, 2, 4} {
		l.change(l.last)
		l.send(regionDrag(x, 1))
		l.draw()
	}
	l.change(l.last)
	l.send(regionRelease(4, 1))
	if got := l.selected(); got != "beta\ngamma" {
		t.Fatalf("the drag selected %q", got)
	}
	if len(l.gestures) != 1 || l.gestures[0].Kind != base.TranscriptDrag || l.gestures[0].Block != l.first || l.gestures[0].Changed {
		t.Fatalf("the drag was reported as %+v", l.gestures)
	}
	first, last := l.Selection().Range()
	if got := l.gestures[0].Range; got != (base.TextRange{Start: first, End: last}) {
		t.Fatalf("the drag reported the range %+v", got)
	}
}

func TestATranscriptDragTakesOnlyTextThatIsStillThere(t *testing.T) {
	l := newLiveTranscript(t)
	l.send(regionPress(6, 1))
	l.send(regionDrag(10, 1))
	l.change(l.last)
	l.send(regionDrag(3, 2))
	if got := l.selected(); got != "delta" {
		t.Fatalf("a drag over changed text selected %q", got)
	}
	l.draw()
	l.send(regionDrag(5, 2))
	if got := l.selected(); got != "delta\nlive 1" {
		t.Fatalf("a drag over the new text selected %q", got)
	}

	l.change(l.last)
	if got := l.selected(); got != "d" || !l.Selection().Dragging() {
		t.Fatalf("losing the text it had reached left the drag with %q", got)
	}
	l.send(regionDrag(10, 1))
	l.send(regionRelease(10, 1))
	if got := l.selected(); got != "delta" || len(l.gestures) != 1 {
		t.Fatalf("the drag ended with %q and was reported as %+v", got, l.gestures)
	}
}

func TestATranscriptDragDoesNotReachOverTextThatIsGone(t *testing.T) {
	for _, test := range []struct {
		name       string
		row        int
		change     func(*liveTranscript)
		to         int
		start, end string
	}{
		{"changed", 0, func(l *liveTranscript) { l.change(l.second) }, 2, "a", "alpha beta\nlive 1\nliv"},
		{"dropped", 1, func(l *liveTranscript) { l.DiscardBefore(l.second) }, 0, "g", "gam"},
		{"dropped and drawn", 1, func(l *liveTranscript) { l.DiscardBefore(l.second); l.draw() }, 0, "g", "gam"},
	} {
		t.Run(test.name, func(t *testing.T) {
			l := newLiveTranscript(t)
			l.send(regionPress(0, test.row))
			earlier := l.root.CapturePresentedInput(regionDrag(2, test.to), l.root.Progress().WrittenSequence)
			test.change(l)
			l.root.HandleInput(earlier)
			if got := l.selected(); got != test.start || !l.Selection().Dragging() {
				t.Fatalf("a drag over the text before the change selected %q", got)
			}
			l.draw()
			l.send(regionDrag(2, test.to))
			if got := l.selected(); got != test.end {
				t.Fatalf("a drag over the text after the change selected %q", got)
			}
		})
	}
}

func TestATranscriptSelectionMadeInCodeFollowsTheRulesOfADrag(t *testing.T) {
	l := newLiveTranscript(t)
	at := func(row, column int) base.TextRange {
		cell, ok := l.Layout().Hit(base.Point{Row: row, Col: column})
		if !ok {
			t.Fatalf("there is no text at %d,%d", row, column)
		}
		return cell
	}
	begin := at(0, 6).Start
	l.Selection().Begin(begin)
	if !l.Selection().Extend(l.Layout(), at(2, 3).End) || l.selected() != "beta\ngamma delta\nlive" {
		t.Fatalf("the selection has %q", l.selected())
	}
	l.change(l.last)
	if first, last := l.Selection().Range(); first != begin || last != begin || !l.Selection().Dragging() {
		t.Fatalf("losing the text it had reached left the selection at %+v to %+v", first, last)
	}

	l.send(regionPress(0, 1))
	l.Selection().Extend(l.Layout(), at(1, 4).End)
	l.send(regionRelease(0, 1))
	if len(l.gestures) != 1 || l.gestures[0].Kind != base.TranscriptDrag || l.gestures[0].Range != (base.TextRange{Start: at(1, 0).Start, End: at(1, 4).End}) {
		t.Fatalf("a press that code extended was reported as %+v", l.gestures)
	}
}

func TestAPressBesideTheTextOnlyEndsADrag(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, model, transcriptBody("alpha beta"))
	transcriptAdd(t, model, &plain{lines: 1})
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 20, 2, 1)
	first, _ := model.Layout().Hit(base.Point{Col: 0})
	last, _ := model.Layout().Hit(base.Point{Col: 4})
	model.Selection().Begin(first.Start)
	model.Selection().Extend(model.Layout(), last.End)
	if root.Handle(regionPress(1, 1)) || model.Selection().Dragging() {
		t.Fatal("a press on a block without text was taken for a selection")
	}
	if got, err := model.Selection().Text(model.Layout()); err != nil || got != "alpha" {
		t.Fatalf("a press beside the text left %q selected: %v", got, err)
	}
}

func TestATranscriptDragEndsWithTheTextItBeganOn(t *testing.T) {
	l := newLiveTranscript(t)
	l.send(regionPress(3, 2))
	l.send(regionDrag(3, 1))
	l.change(l.last)
	if l.Selection().Active() {
		t.Fatal("a drag outlived the text that it began on")
	}
	l.draw()
	l.send(regionDrag(3, 0))
	l.send(regionDrag(3, 2))
	l.send(regionRelease(3, 2))
	if l.Selection().Active() || len(l.gestures) != 0 {
		t.Fatalf("the rest of the drag selected something or was reported as %+v", l.gestures)
	}
}

func TestATranscriptDragDuringAWriteSkipsWhatOnlyOneFrameShows(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	for _, line := range []string{"one", "two", "three", "four"} {
		transcriptAdd(t, model, transcriptBody(line))
	}
	model.Scroll().ToTop()
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 20, 2, 1)
	root.Handle(regionPress(0, 0))
	model.Scroll().By(1)
	transcriptCommit(t, root, 20, 2, 2)
	during := func(time.Time) (written, begun uint64, known bool) { return 1, 2, true }
	drag := regionDrag(2, 1)
	drag.At = time.Now()
	root.HandleInput(root.CaptureInput(drag, during))
	if got, err := model.Selection().Text(model.Layout()); err != nil || got != "o" {
		t.Fatalf("a drag over one of two texts selected %q: %v", got, err)
	}
	drag.Pos = image.Pt(1, 0)
	root.Handle(drag)
	if got, err := model.Selection().Text(model.Layout()); err != nil || got != "one\ntw" {
		t.Fatalf("the drag went on with %q: %v", got, err)
	}
}
