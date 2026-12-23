package base_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestListNavigationDoesNotOverrideLaterManualScroll(t *testing.T) {
	scenes := scenetest.For(t)

	list := base.NewList(base.ListConfig[int]{})
	list.SetItems(make([]int, 30))
	root := scenes.Mount(list)
	surface := grid.NewSurface(12, 5)
	root.Draw(surface.View())
	list.Scroll().By(3)
	root.Draw(surface.View())
	root.Draw(surface.View())
	if list.Scroll().Offset() != 3 {
		t.Fatal("redrawing replayed selection navigation")
	}
	list.Select(12)
	root.Draw(surface.View())
	if list.Scroll().Offset() != 8 {
		t.Fatal("selection change was not revealed")
	}
	list.Select(20)
	list.Scroll().ToTop()
	root.Draw(surface.View())
	if list.Scroll().Offset() != 0 {
		t.Fatal("a pending selection overrode later manual scrolling")
	}
	list.Select(25)
	fail := true
	list.SetRow(func(base.RowView, base.Row[int]) {
		if fail {
			panic("aborted frame")
		}
	})
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("test frame did not abort")
			}
		}()
		root.Draw(surface.View())
	}()
	fail = false
	root.Draw(surface.View())
	if list.Scroll().Offset() != 21 {
		t.Fatal("aborted frame consumed navigation")
	}
	list.Scroll().By(-3)
	root.Draw(surface.View())
	if list.Scroll().Offset() != 18 {
		t.Fatal("committed navigation repeated")
	}
	list.Select(28)
	list.SetItems(nil)
	list.SetItems(make([]int, 30))
	root.Draw(surface.View())
	if list.Scroll().Offset() != 0 {
		t.Fatal("empty list retained stale navigation")
	}
}

func TestMeasuredGroupsKeepAxisUnitsDistinct(t *testing.T) {
	child := scene.NewElement(scene.ElementConfig{Measure: func(axis layout.Axis, _ int) int {
		if axis == layout.Across {
			return 7
		}
		return 2
	}})
	row := scene.NewGroup(scene.GroupConfig{Axis: layout.Across, Items: []scene.Item{{Size: layout.Measured(0, 0), Element: child}}})
	if row.Element().Measure(layout.Across, 10) != 7 || row.Element().Measure(layout.Down, 20) != 2 {
		t.Fatal("horizontal group confused width and height")
	}
	column := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{{Size: layout.Measured(0, 0), Element: row.Element()}}})
	if column.Element().Measure(layout.Down, 20) != 2 {
		t.Fatal("nested horizontal group returned width as height")
	}
}

type alternateCompletion struct{}

func (alternateCompletion) Width(base.Candidate) int { return 9 }
func (alternateCompletion) DrawRow(v grid.View, c base.Candidate, selected bool, look base.Look) {
	mark := "-"
	if selected {
		mark = "+"
	}
	v.Text(0, 0, mark+c.Text, look.Text)
}

func TestCompletionCanReplaceItsAppearance(t *testing.T) {
	scenes := scenetest.For(t)

	completion := base.NewCompletion(base.CompletionConfig{Renderer: alternateCompletion{}})
	completion.Offer(base.Token{}, []base.Candidate{{Text: "one", LabelMatches: []int{0}}, {Text: "two"}})
	if completion.Width() != 9 || completion.Element().Measure(layout.Across, 0) != 9 {
		t.Fatal("custom row width ignored")
	}
	gridtest.RequireRows(t, scenes.Paint(9, 1, completion), []string{"+one....."})
	candidate, _ := completion.Current()
	candidate.LabelMatches[0] = 2
	again, _ := completion.Current()
	if again.LabelMatches[0] != 0 {
		t.Fatal("candidate snapshot exposed mutable storage")
	}
}

func TestTokenLookupSkipsInvalidRepeatedTriggers(t *testing.T) {
	for _, tc := range []struct {
		line, prefix, query string
		atStart             bool
	}{
		{"/foo/bar", "/", "foo/bar", true},
		{"@dir/cafe\u0301@example.com", "@", "dir/cafe\u0301@example.com", false},
		{"@dir/user@example.com", "@", "dir/user@example.com", false},
		{"@目录/user@example.com", "@", "目录/user@example.com", false},
	} {
		token, ok := base.TokenAt(tc.line, len(tc.line), base.Trigger{Prefix: tc.prefix, AtStart: tc.atStart})
		if !ok || token.Start != len(tc.prefix) || token.Query != tc.query {
			t.Fatalf("TokenAt(%q)=%+v,%v", tc.line, token, ok)
		}
	}
}

func TestControlsCommitAmbiguousActionsAtTheirOwnerBoundary(t *testing.T) {
	for _, delayed := range []bool{false, true} {
		for _, kind := range []string{"text", "choice"} {
			t.Run(fmt.Sprintf("%s/%t", kind, delayed), func(t *testing.T) {
				var resolve func()
				keys := &keymap.Map{}
				if delayed {
					keys.SetResolver(func(_ time.Duration, fn func()) func() { resolve = fn; return func() {} })
				}
				g := input.Chord{Rune: 'g'}
				var control interface {
					Bindings() *base.Bindings
					Revision() uint64
				}
				var value func() string
				if kind == "text" {
					editor := base.NewEditor(base.EditorConfig{Initial: "abc", Keys: keys})
					control, value = editor, editor.Text
					keys.Bind(base.DeleteBack, g)
					keys.Bind(base.Undo, g, g)
				} else {
					choice := base.NewSelect(base.SelectConfig[string]{Items: base.Options("a", "b", "c"), Keys: keys})
					control, value = choice, choice.Value
					keys.Bind(base.SelectNext, g)
					keys.Bind(base.SelectLast, g, g)
				}
				before := control.Revision()
				if !control.Bindings().Handle(input.Key{Rune: 'g'}) || control.Revision() != before {
					t.Fatal("ambiguous prefix changed owner early")
				}
				if delayed {
					resolve()
				} else if control.Bindings().Handle(input.Key{Code: input.Esc}) {
					t.Fatal("unbound continuation swallowed")
				}
				want := "ab"
				if kind == "choice" {
					want = "b"
				}
				if value() != want || control.Revision() != before+1 {
					t.Fatalf("resolved=%q revision=%d, want %q once", value(), control.Revision(), want)
				}
			})
		}
	}
}

func TestNewCompletionOfferStartsAtItsFirstRowAfterManualScroll(t *testing.T) {
	scenes := scenetest.For(t)

	candidates := []base.Candidate{{Text: "one"}, {Text: "two"}, {Text: "three"}, {Text: "four"}, {Text: "five"}}
	c := base.NewCompletion(base.CompletionConfig{})
	c.Offer(base.Token{}, candidates)
	root := scenes.Mount(c)
	surface := grid.NewSurface(9, 2)
	root.Draw(surface.View())
	root.Handle(input.Mouse{Action: input.WheelDown})
	root.Draw(surface.View())
	c.Offer(base.Token{Query: "new"}, candidates)
	gridtest.RequireRows(t, scenes.Paint(9, 2, c), []string{"one......", "two......"})
}
