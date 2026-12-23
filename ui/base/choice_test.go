package base_test

import (
	"context"
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// numbered are options whose values are their places.
func numbered(labels ...string) []base.Option[int] {
	options := make([]base.Option[int], len(labels))
	for i, label := range labels {
		options[i] = base.Option[int]{Label: label, Value: i}
	}
	return options
}

func TestAChoiceFollowsTheCursor(t *testing.T) {
	// There is nothing to press. A list that made somebody move to a row and then take
	// it is a list that can be left on a row nobody took.
	field := base.NewSelect(base.SelectConfig[string]{Items: base.Options("fast", "good", "cheap")})
	if field.Value() != "fast" {
		t.Fatalf("started on %q, want the first option", field.Value())
	}
	field.Bindings().Handle(input.Key{Code: input.Down})
	if field.Value() != "good" {
		t.Fatalf("value = %q, want the option the cursor moved to", field.Value())
	}
}

func TestAChoiceIsKnownByItsValue(t *testing.T) {
	options := []base.Option[int]{{Label: "file", Value: 1}, {Label: "folder", Value: 2}}
	field := base.NewSelect(base.SelectConfig[int]{Items: options, Initial: 2})
	if chosen, _ := field.Chosen(); chosen.Label != "folder" || field.Selected() != 1 {
		t.Fatalf("started on %+v, want the option with the initial value", chosen)
	}
	if !field.Choose(1) || field.Choose(3) || field.Value() != 1 {
		t.Fatalf("value = %d, want the option chosen last that was on offer", field.Value())
	}
	if elsewhere := base.NewSelect(base.SelectConfig[int]{Items: options, Initial: 3}); elsewhere.Value() != 1 {
		t.Fatalf("a value that is not on offer started on %d", elsewhere.Value())
	}
}

func TestReplacingOptionsKeepsTheAnswerWhereverItMoved(t *testing.T) {
	field := base.NewSelect(base.SelectConfig[int]{Items: numbered("a", "b", "c"), Initial: 1})
	answer := field.Revision()
	expect := func(step, label string, value int, changed bool) {
		t.Helper()
		chosen, offered := field.Chosen()
		if !offered || chosen.Label != label || field.Value() != value || (field.Revision() != answer) != changed {
			t.Fatalf("%s: %+v (offered %v) at revision %d", step, chosen, offered, field.Revision())
		}
		answer = field.Revision()
	}
	field.SetItems([]base.Option[int]{{Label: "c", Value: 2}, {Label: "a", Value: 0}, {Label: "renamed", Value: 1}})
	expect("moved and renamed", "renamed", 1, false)
	field.SetItems([]base.Option[int]{{Label: "c", Value: 2}, {Label: "a", Value: 0}})
	expect("gone from the last row", "a", 0, true)
	field.SetItems(nil)
	if _, offered := field.Chosen(); offered || field.Revision() != answer {
		t.Fatal("a choice of nothing has an answer, or gave up the one it had")
	}
	field.SetItems(numbered("a", "b"))
	expect("back on offer", "a", 0, false)
}

func TestOptionsAndTheAnswerTheyForceAreOneChange(t *testing.T) {
	field := base.NewSelect(base.SelectConfig[int]{Items: numbered("a", "b", "c"), Initial: 2})
	heard := 0
	observe := func() {
		heard++
		if chosen, _ := field.Chosen(); field.Len() != 2 || chosen.Label != "b" || field.Selected() != 1 {
			t.Errorf("an observer found %d options with %+v chosen on row %d", field.Len(), chosen, field.Selected())
		}
	}
	field.Subscribe(observe)
	field.Owner().Subscribe(observe)
	field.SetItems(numbered("a", "b"))
	if heard != 2 {
		t.Fatalf("an observer of the choice and one of its answer heard %d changes", heard)
	}
}

func TestOptionsThatForceAnAnswerAreRefusedWholeWhileItIsShown(t *testing.T) {
	field := base.NewSelect(base.SelectConfig[int]{Items: numbered("a", "b", "c"), Initial: 2})
	mirror := base.NewSlider(base.SliderConfig{Owner: field.Owner(), Maximum: 2})
	mirror.Element().ReadOnly(func() {
		if failure, _ := configurationFailure(func() { field.SetItems(numbered("a", "b")) }).(error); !errors.Is(failure, scene.ErrBusy) {
			t.Errorf("options changed an answer that was being read: %v", failure)
		}
	})
	if field.Len() != 3 || field.Value() != 2 {
		t.Fatalf("refused options left %d on offer with %d chosen", field.Len(), field.Value())
	}
}

func TestASharedAnswerIsOnlyEverAskedFor(t *testing.T) {
	refused := errors.New("refused")
	var problem error
	asked := 0
	owner := base.NewValue(base.ValueConfig[int]{Initial: 7, Change: func(context.Context, int) (scene.ActionState, error) {
		asked++
		if problem != nil {
			return scene.Unchanged, problem
		}
		return scene.Applied, nil
	}})
	field := base.NewSelect(base.SelectConfig[int]{Owner: owner, Items: numbered("a", "b", "c")})
	field.SetItems(numbered("a", "b"))
	if _, offered := field.Chosen(); offered || field.Value() != 7 || asked != 0 {
		t.Fatalf("an answer that is not on offer became %d after %d requests", field.Value(), asked)
	}
	owner.Set(1)
	if chosen, offered := field.Chosen(); !offered || chosen.Label != "b" || field.Selected() != 1 {
		t.Fatalf("the cursor did not follow the answer: %+v on row %d", chosen, field.Selected())
	}
	problem = refused
	field.Do(base.SelectPrev)
	if field.Selected() != 1 || asked != 1 || !errors.Is(field.Error(), refused) {
		t.Fatalf("a refused request left the cursor on row %d and showed %v", field.Selected(), field.Error())
	}
}

func TestOptionsAreOwnedAndReadAsSnapshots(t *testing.T) {
	options := base.Options("a", "b")
	field := base.NewSelect(base.SelectConfig[string]{Items: options})
	options[0].Label = "changed input"
	field.Items()[1].Label = "changed snapshot"
	if got := field.Items(); !slices.Equal(got, base.Options("a", "b")) {
		t.Fatalf("options = %+v", got)
	}
}

// An answer could not say which of two options it means, so the control keeps the
// options and the answer it had.
func TestOptionsThatShareAValueAreRefusedWhole(t *testing.T) {
	shared := []base.Option[int]{{Label: "first", Value: 1}, {Label: "second", Value: 2}, {Label: "again", Value: 1}}
	one := base.NewSelect(base.SelectConfig[int]{Items: numbered("a", "b"), Initial: 1})
	many := base.NewMultiSelect(base.MultiSelectConfig[int]{Items: numbered("a", "b"), Initial: []int{1}})
	for name, field := range map[string]interface {
		SetItems(options []base.Option[int])
		Items() []base.Option[int]
		Revision() uint64
	}{"select": one, "multi-select": many} {
		t.Run(name, func(t *testing.T) {
			before := field.Revision()
			if configurationFailure(func() { field.SetItems(shared) }) == nil {
				t.Fatal("two options with one value were accepted")
			}
			if one.Value() != 1 || !slices.Equal(many.Taken(), []int{1}) || field.Revision() != before || !slices.Equal(field.Items(), numbered("a", "b")) {
				t.Fatalf("refused options left %+v at revision %d, want %d", field.Items(), field.Revision(), before)
			}
		})
	}
}

func TestPickingSeveralIsMovingAndThenTaking(t *testing.T) {
	// The whole difference between picking one and picking some: here the cursor and
	// the choice are two things.
	field := base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("a", "b", "c")})
	before := field.Revision()
	field.Bindings().Handle(input.Key{Code: input.Down})
	if len(field.Taken()) != 0 || field.Revision() != before {
		t.Fatalf("moving took a choice: %v", field.Taken())
	}
	field.Bindings().Handle(input.Key{Code: input.Character, Rune: ' '})
	if !slices.Equal(field.Taken(), []string{"b"}) {
		t.Fatalf("after taking = %v, want the row under the cursor", field.Taken())
	}
	field.Bindings().Handle(input.Key{Code: input.Character, Rune: ' '})
	if len(field.Taken()) != 0 {
		t.Fatalf("taking it again did not give it back: %v", field.Taken())
	}
}

func TestALimitHoldsHoweverOptionsAreTaken(t *testing.T) {
	field := base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("a", "b", "c"), Limit: 2})
	field.SetTaken([]string{"c", "b", "b", "gone", "a"})
	if got := field.Taken(); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("taken = %v, want the first two options on offer", got)
	}
	field.Do(base.SelectLast)
	if field.Toggle() {
		t.Fatalf("a full answer took another option: %v", field.Taken())
	}
	before := field.Revision()
	field.SetLimit(1)
	if got := field.Taken(); !slices.Equal(got, []string{"a"}) || field.Limit() != 1 || field.Revision() != before+1 {
		t.Fatalf("a lower limit left %v at revision %d", got, field.Revision())
	}
	for name, change := range map[string]func(){
		"negative limit": func() { field.SetLimit(-1) },
		"initial choices too many": func() {
			base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("a", "b"), Limit: 1, Initial: []string{"a", "b"}})
		},
	} {
		if configurationFailure(change) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestReplacingOptionsKeepsWhatWasTakenOfThem(t *testing.T) {
	field := base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("a", "b", "c"), Initial: []string{"b", "c"}})
	field.Do(base.SelectLast)
	before := field.Revision()
	field.SetItems(base.Options("c", "a", "b"))
	if got := field.Taken(); !slices.Equal(got, []string{"c", "b"}) || field.Revision() != before || field.Selected() != 0 {
		t.Fatalf("moved options left %v taken at revision %d with the cursor on row %d", got, field.Revision(), field.Selected())
	}
	field.SetItems(base.Options("a", "b"))
	if got := field.Taken(); !slices.Equal(got, []string{"b"}) || field.Revision() != before+1 {
		t.Fatalf("a removed option left %v taken at revision %d", got, field.Revision())
	}
}

func TestChoicesOfNothingDoNotInventAnswers(t *testing.T) {
	one := base.NewSelect(base.SelectConfig[string]{})
	several := base.NewMultiSelect(base.MultiSelectConfig[string]{})
	for name, control := range map[string]interface {
		base.Control
		SetItems(options []base.Option[string])
		Do(action keymap.Action) bool
	}{"select": one, "multi-select": several} {
		before := control.Revision()
		control.SetItems(nil)
		control.Do(base.SelectNext)
		control.Do(base.Toggle)
		if control.Revision() != before || fieldOf(control).Validate() != nil {
			t.Errorf("%s without options answered at revision %d, want %d", name, control.Revision(), before)
		}
	}
	if _, offered := one.Chosen(); offered || len(several.Taken()) != 0 {
		t.Fatal("a control with nothing on offer has an answer")
	}
	one.SetItems(base.Options("available"))
	if chosen, offered := one.Chosen(); !offered || chosen.Value != "available" {
		t.Fatal("the first options after none left nothing chosen")
	}
}

// A click only ever moved the cursor of a MultiSelect: the pointer could reach every
// option and take none of them.
func TestEveryWayToAnswerTakesTheOptionItReaches(t *testing.T) {
	field := base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("A", "B", "C")})
	root := scenetest.For(t).Mount(field)
	var drawn []bool
	field.SetRow(func(_ base.RowView, row base.Row[base.Option[string]]) { drawn = append(drawn, row.Taken) })
	taken := func() []bool {
		drawn = nil
		root.Draw(grid.NewSurface(8, 3).View())
		return drawn
	}
	taken()
	for _, test := range []struct {
		name   string
		answer func()
		want   []bool
	}{
		{"a click", func() { root.Handle(regionPress(1, 2)); root.Handle(regionRelease(1, 2)) }, []bool{false, false, true}},
		{"a press dragged to another option", func() {
			root.Handle(regionPress(1, 2))
			root.Handle(regionDrag(1, 0))
			root.Handle(regionRelease(1, 0))
		}, []bool{false, false, true}},
		{"space", func() { root.Handle(input.Key{Rune: ' '}) }, []bool{true, false, true}},
		{"another click", func() { root.Handle(regionPress(1, 2)); root.Handle(regionRelease(1, 2)) }, []bool{true, false, false}},
		{"a reply", func() { testcheck.NoError(t, field.Reply("B, C")) }, []bool{false, true, true}},
		{"its method", func() { field.Toggle() }, []bool{false, true, false}},
	} {
		if test.answer(); !slices.Equal(taken(), test.want) {
			t.Fatalf("after %s the options taken are %v, want %v", test.name, drawn, test.want)
		}
	}
}

func TestAChoiceBetweenYesAndNoIsAnsweredWithOneKey(t *testing.T) {
	field := yesOrNo("yes", "no")
	for _, step := range []struct {
		key    input.Key
		answer bool
	}{
		{input.Key{Code: input.Left}, true},
		{input.Key{Code: input.Right}, false},
		{input.Key{Rune: ' '}, true},
		{input.Key{Rune: ' '}, false},
	} {
		if !field.Bindings().Handle(step.key) || field.Value() != step.answer {
			t.Fatalf("%v answered %v", step.key, field.Value())
		}
	}
	if field.Do("fly") {
		t.Fatal("a choice claimed an action nobody taught it")
	}
}

func TestOptionsAcrossTakeAnotherLineWhenTheyDoNotFit(t *testing.T) {
	look := bare()
	look.Ellipsis = "~"
	field := base.NewSelect(base.SelectConfig[string]{
		Axis: layout.Across, Items: base.Options("red", "green", "blue"), Look: look,
	})
	for width, want := range map[int][]string{
		22: {"x.red..-.green..-.blue"},
		21: {"x.red..-.green.......", "-.blue..............."},
		13: {"x.red........", "-.green......", "-.blue......."},
		4:  {"x.r~", "-.g~", "-.b~"},
	} {
		if height := field.HeightForWidth(width); height != len(want) {
			t.Fatalf("height for %d columns = %d, want %d", width, height, len(want))
		}
		gridtest.RequireRows(t, scenetest.For(t).Paint(width, len(want), base.NewSelect(base.SelectConfig[string]{
			Axis: layout.Across, Items: field.Items(), Look: look,
		})), want)
	}
}

func TestOptionsAcrossAreReachedWhereTheyAreDrawn(t *testing.T) {
	scenes := scenetest.For(t)
	field := base.NewSelect(base.SelectConfig[string]{
		Axis: layout.Across, Items: base.Options("red", "green", "blue"), MaxRows: 1, Look: bare(),
	})
	root := scenes.Mount(field)
	surface := grid.NewSurface(14, field.HeightForWidth(14))
	root.Draw(surface.View())
	for _, press := range []struct {
		column int
		value  string
	}{{13, "green"}, {4, "red"}, {5, "red"}, {7, "green"}} {
		root.Handle(regionPress(press.column, 0))
		root.Handle(regionRelease(press.column, 0))
		if field.Value() != press.value {
			t.Fatalf("a press on column %d chose %q, want %q", press.column, field.Value(), press.value)
		}
	}
	if _, hit := field.Hit(image.Pt(5, 0)); hit {
		t.Fatal("the gap between two options belongs to one of them")
	}
	root.Handle(input.Key{Code: input.Right})
	gridtest.RequireRows(t, scenes.Paint(14, 1, field), []string{"x.blue........"})
	var drawn []string
	field.SetRow(func(_ base.RowView, row base.Row[base.Option[string]]) { drawn = append(drawn, row.Text) })
	if scenes.Paint(14, 1, field); !slices.Equal(drawn, []string{"blue"}) {
		t.Fatalf("a frame that shows one option drew %q", drawn)
	}
	if root.Handle(regionPress(1, 0)); field.Value() != "blue" {
		t.Fatalf("a press on the line that scrolled into view chose %q", field.Value())
	}
}

func TestAnAnswerDoesNotMoveTheLabelsBesideIt(t *testing.T) {
	scenes := scenetest.For(t)
	for _, test := range []struct {
		name string
		look base.Look
		axis layout.Axis
		rows [2][]string
	}{
		{"across", base.Look{Taken: "XX"}, layout.Across, [2][]string{{"XX.one.....two.."}, {"...one..XX.two.."}}},
		{"tab in taken", base.Look{Taken: "a\tb", Free: "-"}, layout.Down, [2][]string{{"a.......b.one...", "-.........two..."}, {"-.........one...", "a.......b.two..."}}},
		{"tab in free", base.Look{Taken: "+", Free: "a\tb"}, layout.Down, [2][]string{{"+.........one...", "a.......b.two..."}, {"a.......b.one...", "+.........two..."}}},
		{"filtered mark", base.Look{Taken: "❤\n\ufe0fX", Free: "-"}, layout.Down, [2][]string{{"❤X.one..........", "-..two.........."}, {"-..one..........", "❤X.two.........."}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			field := base.NewSelect(base.SelectConfig[int]{Axis: test.axis, Items: numbered("one", "two"), Look: test.look})
			for answer, want := range test.rows {
				field.Choose(answer)
				gridtest.RequireRows(t, scenes.Paint(16, len(want), field), want)
			}
		})
	}
}

func TestOptionsAreReachedByTheWidthTheirLabelsAreDrawnWith(t *testing.T) {
	scenes := scenetest.For(t)
	field := base.NewSelect(base.SelectConfig[bool]{
		Axis: layout.Across, Items: base.YesNo("a\tb", "N"), Initial: true, Look: base.Look{Taken: "❤\n\ufe0fX", Free: "-"},
	})
	gridtest.RequireRows(t, scenes.Paint(18, 1, field), []string{"❤X.a.......b..-..N"})
	root := scenes.Mount(field)
	for _, press := range []struct {
		column int
		answer bool
	}{{17, false}, {12, false}, {11, true}, {13, true}, {14, false}} {
		root.Handle(regionPress(press.column, 0))
		root.Handle(regionRelease(press.column, 0))
		if field.Value() != press.answer {
			t.Fatalf("a press on column %d answered %v", press.column, field.Value())
		}
	}
}
