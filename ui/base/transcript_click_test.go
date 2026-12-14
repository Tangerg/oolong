package base_test

import (
	"image"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTranscriptClickRunsBelongToThePresentedTextMapping(t *testing.T) {
	for _, test := range []struct {
		name      string
		point     image.Point
		nextWidth int
		scroll    int
		want      string
	}{
		{"repaint", image.Pt(1, 0), 20, 0, "alpha"},
		{"scroll", image.Pt(1, 0), 20, 1, ""},
		{"reflow", image.Pt(1, 1), 6, 0, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			model := transcriptModel(t, base.TranscriptConfig{})
			transcriptAdd(t, model, transcriptBody("alpha beta\ngamma delta\nomega tail"))
			model.Scroll().ToTop()
			root := transcriptScene(t, model)
			transcriptCommit(t, root, 20, 2, 1)
			started := time.Now()
			click := func(elapsed time.Duration) {
				press := input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: test.point, At: started.Add(elapsed)}
				if !root.Handle(press) {
					t.Fatal("presented text refused the click")
				}
				press.Action = input.MouseUp
				root.Handle(press)
			}
			click(0)
			model.Scroll().By(test.scroll)
			transcriptCommit(t, root, test.nextWidth, 2, 2)
			click(50 * time.Millisecond)
			got, err := model.Selection().Text(model.Layout())
			if err != nil || got != test.want {
				t.Fatalf("selected %q, want %q: %v", got, test.want, err)
			}
		})
	}
}

// A click that does not drag selects nothing, so it neither highlights the cell it
// landed on nor gives a copy that one character; a drag still selects.
func TestATranscriptClickSelectsNothingAndADragSelects(t *testing.T) {
	model := transcriptModel(t, base.TranscriptConfig{})
	transcriptAdd(t, model, transcriptBody("alpha beta"))
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 20, 1, 1)
	press := input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(1, 0)}
	root.Handle(press)
	root.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft, Pos: image.Pt(1, 0)})
	if model.Selection().Active() {
		t.Fatal("a click left a selection")
	}
	press.At = press.At.Add(time.Second)
	root.Handle(press)
	root.Handle(input.Mouse{Action: input.MouseDrag, Button: input.ButtonLeft, Pos: image.Pt(4, 0)})
	root.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft, Pos: image.Pt(4, 0)})
	if got, err := model.Selection().Text(model.Layout()); err != nil || got != "lpha" {
		t.Fatalf("dragged selection = %q, %v", got, err)
	}
}

func TestTranscriptReportsCompletedGesturesOnce(t *testing.T) {
	var got []base.TranscriptGesture
	model := transcriptModel(t, base.TranscriptConfig{Gesture: func(g base.TranscriptGesture) { got = append(got, g) }})
	id := transcriptAdd(t, model, transcriptBody("alpha beta")).ID()
	root := transcriptScene(t, model)
	transcriptCommit(t, root, 20, 2, 1)
	mouse := input.Mouse{At: time.Now(), Button: input.ButtonLeft}
	send := func(action input.MouseAction, x int) {
		mouse.Action, mouse.Pos = action, image.Pt(x, 0)
		root.Handle(mouse)
	}
	for range 3 {
		send(input.MouseDown, 1)
		send(input.MouseUp, 1)
		mouse.At = mouse.At.Add(50 * time.Millisecond)
	}
	mouse.At = mouse.At.Add(time.Second)
	send(input.MouseDown, 1)
	send(input.MouseDrag, 6)
	send(input.MouseUp, 6)
	send(input.MouseDown, 2)
	send(input.MouseCancel, 2)
	send(input.MouseUp, 2)
	want := []base.GestureKind{base.TranscriptClick, base.TranscriptWord, base.TranscriptLine, base.TranscriptDrag}
	if len(got) != len(want) {
		t.Fatalf("gestures: %v", got)
	}
	for i, g := range got {
		if g.Kind != want[i] || g.Block != id || g.Row != 0 || (i > 0 && !g.Range.Start.Before(g.Range.End)) {
			t.Fatalf("gesture %d: %+v", i, g)
		}
	}
}
