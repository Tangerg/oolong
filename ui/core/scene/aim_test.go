package scene_test

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// frameSteps are the orders in which a frame can be prepared, written and settled. A fast
// writer ends before the commit, and a frame without output is never written.
var frameSteps = []string{
	"prepare begin end commit",
	"prepare begin commit end",
	"prepare commit begin end",
	"prepare commit-unwritten",
	"prepare commit-reused",
	"prepare abort",
}

// passage moves a root from frame before, if there is one, to the next.
type passage struct {
	root       *scene.Root
	before     uint64
	candidate  *scene.Prepared
	begin, end time.Time
}

func newPassage(t *testing.T, root *scene.Root, before uint64) *passage {
	t.Helper()
	if before != 0 {
		draw(t, root, 4, 4, before)
		root.Wrote(before)
	}
	time.Sleep(time.Nanosecond)
	return &passage{root: root, before: before}
}

// step takes a while, as everything in a terminal does.
func (p *passage) step(t *testing.T, name string) {
	t.Helper()
	time.Sleep(time.Nanosecond)
	switch name {
	case "prepare":
		candidate, err := p.root.Prepare(grid.NewSurface(4, 4).View())
		testcheck.NoError(t, err)
		p.candidate = candidate
	case "begin":
		p.begin = time.Now()
	case "end":
		p.end = time.Now()
	case "commit":
		p.candidate.Commit(p.before + 1)
	case "commit-unwritten":
		p.candidate.Commit(0)
	case "commit-reused":
		p.candidate.Commit(p.before)
	case "abort":
		p.candidate.Abort()
	default:
		t.Fatalf("unknown step %q", name)
	}
	time.Sleep(time.Nanosecond)
}

// writtenAt answers as the writer of the frame does.
func (p *passage) writtenAt(at time.Time) (written, begun uint64, known bool) {
	written, begun = p.before, p.before
	if !p.begin.IsZero() && at.After(p.begin) {
		begun++
	}
	if !p.end.IsZero() && at.After(p.end) {
		written++
	}
	return written, begun, true
}

// passed reports whether step comes before the place at in order.
func passed(order []string, step string, at int) bool {
	i := slices.IndexFunc(order, func(name string) bool { return strings.HasPrefix(name, step) })
	return i >= 0 && i < at
}

const (
	noFrame = iota
	oldFrame
	eitherFrame
	newFrame
)

// shownAt tells from the order alone which frame the terminal showed at a place in it.
func shownAt(order []string, at int, before uint64) int {
	written := slices.Contains(order, "begin")
	switch {
	case written && passed(order, "end", at), !written && passed(order, "commit", at):
		return newFrame
	case before == 0:
		return noFrame
	case passed(order, "begin", at):
		return eitherFrame
	default:
		return oldFrame
	}
}

func TestAPointerGetsTheFrameShownWhenItArrived(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, before := range []uint64{0, 1} {
			for _, steps := range frameSteps {
				order := strings.Fields(steps)
				for arrives := range len(order) + 1 {
					for captured := arrives; captured <= len(order); captured++ {
						name := fmt.Sprintf("%s, after %d frames, arrives at %d and is captured at %d", steps, before, arrives, captured)
						var number, shared scene.Snapshot[int]
						frame, got, agreed, latest := oldFrame, noFrame, 0, false
						r := root(t, scene.NewElement(scene.ElementConfig{
							Paint: func(f scene.Frame) { number.Stage(f, frame); shared.Stage(f, 7) },
							Handle: func(event scene.Event) scene.EventResult {
								got = eitherFrame
								if shown, known := event.Read(&number, same); known {
									got = shown
								}
								agreed, _ = event.Read(&shared, same)
								latest = event.CurrentLayout()
								return scene.EventResult{Consumed: true}
							},
						}))
						p := newPassage(t, r, before)
						frame = newFrame
						var at time.Time
						var press scene.CapturedInput
						for i := range len(order) + 1 {
							if i == arrives {
								at = time.Now()
							}
							if i == captured {
								press = r.CaptureInput(input.Mouse{Action: input.MouseDown, At: at}, p.writtenAt)
							}
							if i < len(order) {
								p.step(t, order[i])
							}
						}
						want := shownAt(order, arrives, before)
						if delivered := r.HandleInput(press); got != want || delivered != (want != noFrame) {
							t.Errorf("%s: the press got frame %d, want %d", name, got, want)
						}
						if want != noFrame && agreed != 7 {
							t.Errorf("%s: what every frame shows was not known", name)
						}
						if last := want == newFrame || want == oldFrame && passed(order, "abort", len(order)); latest != last {
							t.Errorf("%s: the press belongs to the latest layout = %t, want %t", name, latest, last)
						}
					}
				}
			}
		}
	})
}

func TestAFrameCommittedWhileTheWriterAnswersCounts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, value, hit := inputProjection(t, 0)
		draw(t, r, 1, 1, 1)
		press := r.CaptureInput(input.Mouse{Action: input.MouseDown}, func(time.Time) (written, begun uint64, known bool) {
			*value = 2
			draw(t, r, 1, 1, 2)
			return 2, 2, true
		})
		r.HandleInput(press)
		if *hit != 2 {
			t.Fatalf("the press got frame %d, want the one that had been written", *hit)
		}
	})
}

// A source that has seen a frame names it, whatever the clock says.
func TestAPointerGetsTheFrameItsSourceHasSeen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, before := range []uint64{0, 1} {
			for _, steps := range frameSteps {
				order := strings.Fields(steps)
				for seen := range len(order) + 1 {
					var number scene.Snapshot[int]
					frame, got := oldFrame, noFrame
					r := root(t, scene.NewElement(scene.ElementConfig{
						Paint: func(f scene.Frame) { number.Stage(f, frame) },
						Handle: func(event scene.Event) scene.EventResult {
							got, _ = event.Read(&number, same)
							return scene.EventResult{Consumed: true}
						},
					}))
					p := newPassage(t, r, before)
					frame = newFrame
					var press scene.CapturedInput
					for i := range len(order) + 1 {
						if i == seen {
							written, _, _ := p.writtenAt(time.Now())
							press = r.CapturePresentedInput(input.Mouse{Action: input.MouseDown}, written)
						}
						if i < len(order) {
							p.step(t, order[i])
						}
					}
					want := shownAt(order, seen, before)
					if want == eitherFrame {
						want = oldFrame
					}
					if press.Input() != nil {
						r.HandleInput(press)
					}
					if got != want {
						t.Errorf("%s, after %d frames, seen at %d: the press got frame %d, want %d", steps, before, seen, got, want)
					}
				}
			}
		}
	})
}

func TestAPointerDuringAWriteHitsOnlyWhatBothFramesShowThere(t *testing.T) {
	rows := func(first, end int) image.Rectangle { return image.Rect(0, first, 4, end) }
	for _, test := range []struct {
		name          string
		first, second image.Rectangle
		content       string
		want          string
	}{
		{"unchanged", rows(0, 2), rows(2, 3), "old", "first"},
		{"larger", rows(0, 3), rows(3, 4), "old", "first"},
		{"moved under the pointer", rows(1, 3), rows(0, 1), "old", ""},
		{"another one there", rows(2, 4), rows(0, 2), "old", ""},
		{"gone", rows(0, 0), rows(2, 3), "old", ""},
		{"other content", rows(0, 2), rows(2, 3), "new", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				hit := ""
				areas := []image.Rectangle{rows(0, 2), rows(2, 3)}
				content := "old"
				button := func(name string) scene.Element {
					return scene.NewElement(scene.ElementConfig{
						Content: func() scene.ContentVersion { return scene.ContentVersion{ID: content} },
						Handle: func(scene.Event) scene.EventResult {
							hit = name
							return scene.EventResult{Consumed: true}
						},
					})
				}
				r := root(t, scene.NewGroup(scene.GroupConfig{
					Items:  []scene.Item{{Element: button("first")}, {Element: button("second")}},
					Layout: func(scene.Space, []scene.Item) []image.Rectangle { return areas },
				}).Element())
				p := newPassage(t, r, 1)
				areas, content = []image.Rectangle{test.first, test.second}, test.content
				p.step(t, "prepare")
				p.step(t, "begin")
				press := r.CaptureInput(input.Mouse{Action: input.MouseDown, Pos: image.Pt(0, 1)}, p.writtenAt)
				p.step(t, "commit")
				p.step(t, "end")
				if delivered := r.HandleInput(press); hit != test.want || delivered != (test.want != "") {
					t.Fatalf("the press hit %q, want %q", hit, test.want)
				}
			})
		})
	}
}

// A report of unknown place tells nothing about the gesture, so only the release of one
// ends it.
func TestAGestureOutlivesTheFramesItCrosses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, moves := range []bool{false, true} {
			for _, steps := range frameSteps {
				order := strings.Fields(steps)
				for _, action := range []input.MouseAction{input.MouseDrag, input.MouseUp} {
					for arrives := range len(order) + 1 {
						name := fmt.Sprintf("%s, control moves=%t, %v at %d", steps, moves, action, arrives)
						held := control()
						area := image.Rect(0, 0, 4, 1)
						r := root(t, scene.NewGroup(scene.GroupConfig{
							Items:  []scene.Item{{Element: held.element}},
							Layout: func(scene.Space, []scene.Item) []image.Rectangle { return []image.Rectangle{area} },
						}).Element())
						p := newPassage(t, r, 1)
						r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft})
						if moves {
							area = image.Rect(0, 1, 4, 2)
						}
						var report scene.CapturedInput
						for i := range len(order) + 1 {
							if i == arrives {
								report = r.CaptureInput(input.Mouse{Action: action, Button: input.ButtonLeft, Pos: image.Pt(3, 3)}, p.writtenAt)
							}
							if i < len(order) {
								p.step(t, order[i])
							}
						}
						r.HandleInput(report)
						r.HandleInput(r.CaptureInput(input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft}, p.writtenAt))
						lost := moves && shownAt(order, arrives, 1) == eitherFrame
						want := []input.MouseAction{input.MouseDown}
						switch {
						case !lost:
							want = append(want, action)
						case action == input.MouseUp:
							want = append(want, input.MouseCancel)
						}
						if action == input.MouseDrag {
							want = append(want, input.MouseUp)
						}
						if got := mouseActions(held.events); !slices.Equal(got, want) {
							t.Errorf("%s: the control heard %v, want %v", name, got, want)
						}
					}
				}
			}
		}
	})
}

// Whatever moves between a press and its release moves under a pointer that rests.
func TestAPointerThatRestsStaysOnWhatItPressed(t *testing.T) {
	type answer struct {
		written, begun uint64
		known          bool
	}
	settled := answer{written: 2, begun: 2, known: true}
	for _, test := range []struct {
		name   string
		path   []image.Point
		writer answer
		want   []image.Point
	}{
		{"on the next frame", []image.Point{{X: 1, Y: 1}}, settled, []image.Point{{X: 1}}},
		{"while that is written", []image.Point{{X: 1, Y: 1}}, answer{written: 1, begun: 2, known: true}, []image.Point{{X: 1}}},
		{"while nobody knows the frame", []image.Point{{X: 1, Y: 1}}, answer{}, []image.Point{{X: 1}}},
		{"and is reported again", []image.Point{{X: 1, Y: 1}, {X: 1, Y: 1}}, settled, []image.Point{{X: 1}, {X: 1}}},
		{"until it moves", []image.Point{{X: 2, Y: 2}, {X: 2, Y: 2}}, settled, []image.Point{{X: 2}, {X: 2}}},
		{"but not once it is back", []image.Point{{X: 2, Y: 2}, {X: 1, Y: 1}}, settled, []image.Point{{X: 2}, {X: 1, Y: -1}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				row, pressed := 1, control()
				r := root(t, scene.NewGroup(scene.GroupConfig{
					Items:  []scene.Item{item("pressed", pressed.element)},
					Layout: func(scene.Space, []scene.Item) []image.Rectangle { return []image.Rectangle{grid.Area(0, row, 4, 1)} },
				}).Element())
				frame := func(sequence uint64) {
					draw(t, r, 4, 4, sequence)
					r.Wrote(sequence)
					time.Sleep(time.Nanosecond)
				}
				frame(1)
				if !r.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(1, 1)}) {
					t.Fatal("the control refused the press")
				}
				row = 2
				frame(2)
				for i, at := range test.path {
					report := input.Mouse{Action: input.MouseDrag, Button: input.ButtonLeft, Pos: at, At: time.Now()}
					if i == len(test.path)-1 {
						report.Action = input.MouseUp
					}
					r.HandleInput(r.CaptureInput(report, func(time.Time) (uint64, uint64, bool) {
						return test.writer.written, test.writer.begun, test.writer.known
					}))
				}
				var got []image.Point
				for _, event := range pressed.events[1:] {
					got = append(got, event.(input.Mouse).Pos)
				}
				if !slices.Equal(got, test.want) {
					t.Fatalf("the pressed control heard of %v, want %v", got, test.want)
				}
			})
		})
	}
}

func TestAReportFromBeforeAResizeEndsNoLaterHover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		hovered := control()
		r := root(t, scene.NewGroup(scene.GroupConfig{Items: []scene.Item{
			item("hovered", hovered.element), item("space", scene.NewElement(scene.ElementConfig{})),
		}}).Element())
		frame := func(sequence uint64) {
			draw(t, r, 4, 2, sequence)
			r.Wrote(sequence)
			time.Sleep(time.Nanosecond)
		}
		frame(1)
		beside := capture(r, input.Mouse{Action: input.MouseMove, Pos: image.Pt(0, 1)})
		r.InvalidateGeometry()
		frame(2)
		r.Handle(input.Mouse{Action: input.MouseMove})
		r.HandleInput(beside)
		if got := mouseActions(hovered.events); !slices.Equal(got, []input.MouseAction{input.MouseMove}) {
			t.Fatalf("the control heard %v", got)
		}
	})
}
