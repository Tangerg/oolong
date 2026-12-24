package base_test

import (
	"image"
	"strconv"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// A press can arrive while a frame is written, so that nobody knows whether the pointer was
// aimed at that frame or at the one before.
func TestAPressBetweenTwoFramesActsOnlyOnWhatBothShow(t *testing.T) {
	type fixture struct {
		element scene.Element
		state   func() string
		// change makes the next frame show something else under the pointer.
		change func()
	}
	width := 0
	for _, test := range []struct {
		name  string
		point image.Point
		build func() fixture
		want  string
	}{
		{"list", image.Pt(1, 1), func() fixture {
			list := base.NewList(base.ListConfig[int]{Items: []int{0, 1, 2, 3, 4}})
			return fixture{list.Element(), func() string { return strconv.Itoa(list.Selected()) }, func() { list.Scroll().By(1) }}
		}, "1"},
		{"transcript", image.Pt(1, 1), func() fixture {
			transcript := transcriptModel(t, base.TranscriptConfig{})
			for _, line := range []string{"a", "b", "c", "d", "e"} {
				transcriptAdd(t, transcript, transcriptBody(line))
			}
			transcript.Scroll().ToTop()
			return fixture{transcript.Element(), func() string {
				id, _ := transcript.Current()
				return strconv.Itoa(transcript.BlockIndex(id))
			}, func() { transcript.Scroll().By(1) }}
		}, "1"},
		{"editor", image.Pt(0, 1), func() fixture {
			editor := base.NewEditor(base.EditorConfig{Initial: "a\nb\nc\nd\ne"})
			editor.SetCursor(text.Position{})
			return fixture{editor.Element(), func() string { return strconv.Itoa(editor.Cursor().Line) }, func() { editor.Scroll().By(1) }}
		}, "1"},
		{"slider", image.Pt(5, 0), func() fixture {
			slider := base.NewSlider(base.SliderConfig{Maximum: 100, Initial: 30})
			return fixture{slider.Element(), func() string { return strconv.Itoa(slider.Value()) }, func() { width = 21 }}
		}, "50"},
		{"dialog", image.Pt(9, 1), func() fixture {
			area := image.Rect(1, 0, 6, 3)
			dialog := base.NewDialog(base.DialogConfig{
				Initial: true, Content: scene.NewElement(scene.ElementConfig{}), DismissOutside: true,
				Place: func(image.Point) image.Rectangle { return area },
			})
			return fixture{dialog.Element(), func() string { return strconv.FormatBool(dialog.Open()) }, func() {
				area = image.Rect(1, 0, 11, 3)
				dialog.Element().Invalidate()
			}}
		}, "false"},
	} {
		for _, changes := range []bool{false, true} {
			t.Run(test.name+"/changes="+strconv.FormatBool(changes), func(t *testing.T) {
				control := test.build()
				width = 11
				root, err := scene.NewRoot(scene.RootConfig{Element: control.element})
				testcheck.NoError(t, err)
				t.Cleanup(root.Close)
				transcriptCommit(t, root, width, 3, 1)
				want := test.want
				if changes {
					want = control.state()
					control.change()
				}
				transcriptCommit(t, root, width, 3, 2)
				root.HandleInput(root.CaptureInput(
					input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: test.point},
					func(time.Time) (written, begun uint64, known bool) { return 1, 2, true },
				))
				if got := control.state(); got != want {
					t.Fatalf("the press left %s, want %s", got, want)
				}
			})
		}
	}
}
