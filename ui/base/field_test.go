package base_test

import (
	"errors"
	"fmt"
	"image"
	"runtime"
	"slices"
	"testing"
	"weak"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestAFieldPutsALabelAndAProblemAroundAnyControl(t *testing.T) {
	problem := errors.New("not this\nor that")
	items := base.RowsConfig[string]{Items: []string{"a", "b"}, Text: itself}
	for _, test := range []struct {
		name    string
		control base.Control
		rows    []string
	}{
		{"line", base.NewEditor(base.EditorConfig{Initial: "ada", SingleLine: true}), []string{"ada............."}},
		{"paragraph", base.NewEditor(base.EditorConfig{Initial: "one\ntwo"}), []string{"one.............", "two............."}},
		{"number", base.NewSlider(base.SliderConfig{Initial: 4, Maximum: 9}), []string{"4..............."}},
		{"choice", base.NewSelect(base.SelectConfig[string]{Items: base.Options("a", "b")}), []string{"a...............", "b..............."}},
		{"several choices", base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("a", "b")}), []string{"a...............", "b..............."}},
		{"yes or no", yesOrNo("yes", "no"), []string{"yes..no........."}},
		{"list", base.NewList(base.ListConfig[string]{RowsConfig: items}), []string{"a...............", "b..............."}},
		{"tree", base.NewTree(base.TreeConfig[string]{RowsConfig: items}), []string{"a...............", "b..............."}},
		{"the application's own", newObservedControl(), []string{"................"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			scenes := scenetest.For(t)
			field := base.NewField(base.FieldConfig{Label: "Answer", Control: test.control, Check: func() error { return problem }})
			want := append([]string{"Answer.........."}, test.rows...)
			gridtest.RequireRows(t, scenes.Paint(16, field.HeightForWidth(16), field), want)
			if err := field.Validate(); !errors.Is(err, problem) {
				t.Fatalf("check returned %v", err)
			}
			gridtest.RequireRows(t, scenes.Paint(16, field.HeightForWidth(16), field), append(want, "not this; or tha"))
			node := observedNode(t, scenes.Mount(field).Root, test.control.Element())
			if node.Name != "Answer" || !node.State.Has(scene.StateInvalid) || node.Description != problem.Error() {
				t.Fatalf("assistive clients are told %+v", node.Semantic)
			}
		})
	}
}

func TestAProblemIsReadableWhereThereIsRoomForOneRow(t *testing.T) {
	field := base.NewField(base.FieldConfig{
		Label: "Name", Control: newObservedControl(), Check: func() error { return errors.New("required") },
	})
	if field.Validate() == nil {
		t.Fatal("the check found nothing to show")
	}
	gridtest.RequireRows(t, scenetest.For(t).Paint(8, 1, field), []string{"required"})
}

func TestAFieldWithoutALabelLeavesTheNameToItsControl(t *testing.T) {
	slider := base.NewSlider(base.SliderConfig{Label: "Volume", Maximum: 9})
	field := fieldOf(slider)
	if height := field.HeightForWidth(10); height != 1 {
		t.Fatalf("a field with nothing to add takes %d rows", height)
	}
	root := semanticOwner(t, field.Element())
	if node := observedNode(t, root, slider.Element()); node.Name != "Volume" {
		t.Fatalf("the control lost its own name: %+v", node.Semantic)
	}
	field.SetLabel("Loudness")
	if node := observedNode(t, root, slider.Element()); node.Name != "Loudness" {
		t.Fatalf("the control ignored the label beside it: %+v", node.Semantic)
	}
}

type absentControl struct{ base.Control }

func TestAFieldRequiresAControl(t *testing.T) {
	for name, control := range map[string]base.Control{"nil": nil, "typed nil": (*absentControl)(nil)} {
		if got := configurationFailure(func() { fieldOf(control) }); got != "base: a field requires a control" {
			t.Errorf("%s control: %v", name, got)
		}
	}
}

func TestAnAnswerIsCheckedOnTheWayOutAndNotOnTheWayIn(t *testing.T) {
	missing := errors.New("required")
	checks := 0
	field, editor := lineField("Name", "", func(value string) error {
		checks++
		return required(missing)(value)
	})
	other := scene.NewElement(scene.ElementConfig{Focusable: func() bool { return true }})
	group := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: other}, {Element: field.Element()}}})
	root := scenetest.For(t).Mount(group)
	focus := func(element scene.Element) {
		focusElement(t, element)
		root.FlushNotifications()
	}
	focus(editor.Element())
	if field.Error() != nil || checks != 0 {
		t.Fatalf("a field complained on arrival: %v", field.Error())
	}
	focus(other)
	if !errors.Is(field.Error(), missing) || checks != 1 {
		t.Fatalf("leaving ran the check %d times and found %v", checks, field.Error())
	}
	focus(editor.Element())
	testcheck.NoError(t, group.Set(scene.Item{Element: other}))
	root.FlushNotifications()
	if checks != 2 {
		t.Fatalf("a field that was removed while it had focus ran %d checks, want 2", checks)
	}
}

// Every control says which answer a check was about, or a problem could outlive the
// answer it was found in.
func TestAProblemEndsWithTheAnswerItWasFoundIn(t *testing.T) {
	problem := errors.New("not this one")
	line := base.NewEditor(base.EditorConfig{Initial: "a"})
	number := base.NewSlider(base.SliderConfig{Maximum: 9})
	one := base.NewSelect(base.SelectConfig[string]{Items: base.Options("a", "b")})
	several := base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("a", "b")})
	list := base.NewList(base.ListConfig[string]{Items: []string{"a", "b"}})
	tree := base.NewTree(outline("a", "b"))
	for _, test := range []struct {
		name       string
		control    base.Control
		away, back func()
	}{
		{"line", line, func() { line.SetText("b") }, func() { line.SetText("a") }},
		{"number", number, func() { number.Do(base.Increase) }, func() { number.Do(base.Decrease) }},
		{"choice", one, func() { one.Do(base.SelectNext) }, func() { one.Do(base.SelectPrev) }},
		{"several choices", several, func() { several.Do(base.Toggle) }, func() { several.Do(base.Toggle) }},
		{"list", list, func() { list.Do(base.SelectNext) }, func() { list.Do(base.SelectPrev) }},
		{"tree", tree, func() { tree.Do(base.SelectNext) }, func() { tree.Do(base.SelectPrev) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			field := base.NewField(base.FieldConfig{Control: test.control, Check: func() error { return problem }})
			if err := field.Validate(); !errors.Is(err, problem) || !errors.Is(field.Error(), problem) {
				t.Fatalf("check returned %v and left %v", err, field.Error())
			}
			test.away()
			if field.Error() != nil {
				t.Fatal("the problem stayed with another answer")
			}
			test.back()
			if field.Error() != nil {
				t.Fatal("the problem came back with an answer nobody has checked since")
			}
		})
	}
}

func TestChangingARuleRevokesWhatItFoundWithoutRunningIt(t *testing.T) {
	denied := errors.New("the rule refuses this answer")
	allowed, calls := false, 0
	check := func() error {
		calls++
		if allowed {
			return nil
		}
		return denied
	}
	field := base.NewField(base.FieldConfig{Control: newObservedControl(), Check: check})
	for name, change := range map[string]func(){
		"what it depends on": field.InvalidateValidation,
		"the same rule":      func() { field.SetCheck(check) },
	} {
		if err := field.Validate(); !errors.Is(err, denied) {
			t.Fatal(err)
		}
		before := calls
		if change(); field.Error() != nil || calls != before {
			t.Fatalf("changing %s left %v after %d more checks", name, field.Error(), calls-before)
		}
	}
	allowed = true
	testcheck.NoError(t, field.Validate())
	allowed, calls = false, 0
	field.SetCheck(nil)
	if err := field.Validate(); err != nil || calls != 0 {
		t.Fatalf("a removed rule still found %v", err)
	}
}

func TestACheckThatMakesItselfObsoletePublishesNothing(t *testing.T) {
	old, latest := errors.New("obsolete finding"), errors.New("current finding")
	var field *base.Field
	var editor *base.Editor
	for _, test := range []struct {
		name   string
		during func()
		shown  error
	}{
		{"checks again", func() { _ = field.Validate() }, latest},
		{"takes another reply", func() { _ = field.Reply("next") }, latest},
		{"changes the answer", func() { editor.SetText("next") }, nil},
		{"changes the rule", func() { field.SetCheck(func() error { return latest }) }, nil},
		{"changes what it depends on", func() { field.InvalidateValidation() }, nil},
	} {
		for _, start := range []string{"validate", "reply"} {
			t.Run(test.name+"/"+start, func(t *testing.T) {
				first := true
				field, editor = lineField("", "", func(string) error {
					if !first {
						return latest
					}
					first = false
					test.during()
					return old
				})
				check := field.Validate
				if start == "reply" {
					check = func() error { return field.Reply("first") }
				}
				if err := check(); !errors.Is(err, base.ErrValidationSuperseded) || !errors.Is(field.Error(), test.shown) {
					t.Fatalf("obsolete check returned %v and left %v, want %v", err, field.Error(), test.shown)
				}
				if err := field.Validate(); !errors.Is(err, latest) {
					t.Fatalf("the next check returned %v", err)
				}
			})
		}
	}
}

// A rule can depend on another field, and pass on that its check came to nothing. A
// reader has no use for that as a problem with this answer.
func TestACheckThatEndedElsewhereIsNoProblemWithTheAnswer(t *testing.T) {
	field := base.NewField(base.FieldConfig{Control: newObservedControl(), Check: func() error {
		return fmt.Errorf("the other field: %w", base.ErrValidationSuperseded)
	}})
	if err := field.Validate(); !errors.Is(err, base.ErrValidationSuperseded) || field.Error() != nil {
		t.Fatalf("check returned %v and left %v", err, field.Error())
	}
}

func TestAFindingChangesWhatAnObserverOfItsCheckRead(t *testing.T) {
	problem := errors.New("not this one")
	var root *scene.Root
	var during uint64
	field := base.NewField(base.FieldConfig{Control: newObservedControl(), Check: func() error {
		during = root.Progress().ModelRevision
		return problem
	}})
	root = semanticOwner(t, field.Element())
	_ = field.Validate()
	if after := root.Progress().ModelRevision; !errors.Is(field.Error(), problem) || after <= during {
		t.Fatalf("revision %d describes the field with and without %v", after, field.Error())
	}
}

func TestAnInterruptedCheckLeavesNothingFound(t *testing.T) {
	for _, start := range []string{"validate", "reply"} {
		for _, exit := range []string{"panic", "Goexit"} {
			t.Run(start+"/"+exit, func(t *testing.T) {
				problem := errors.New("found earlier")
				interrupt := false
				field, _ := lineField("", "answer", func(string) error {
					if interrupt && exit == "Goexit" {
						runtime.Goexit()
					}
					if interrupt {
						panic("interrupted callback")
					}
					return problem
				})
				root := semanticOwner(t, field.Element())
				if err := field.Validate(); !errors.Is(err, problem) {
					t.Fatal(err)
				}
				changed := root.Changes()
				interrupt = true
				runInterruptedCallback(t, exit, func() {
					if start == "reply" {
						_ = field.Reply("answer")
					} else {
						_ = field.Validate()
					}
				})
				if field.Error() != nil {
					t.Fatalf("an interrupted check left its predecessor's finding: %v", field.Error())
				}
				select {
				case <-changed:
				default:
					t.Fatal("the scene still shows the finding that was revoked")
				}
			})
		}
	}
}

func TestAFieldCannotBeCheckedOrChangedWhileItIsRead(t *testing.T) {
	problem := errors.New("found before the frame")
	changes := func(field *base.Field) map[string]func() {
		return map[string]func(){
			"check":            func() { _ = field.Validate() },
			"replace the rule": func() { field.SetCheck(nil) },
			"revoke":           field.InvalidateValidation,
		}
	}
	for _, phase := range []string{"observation", "presentation"} {
		t.Run(phase, func(t *testing.T) {
			control := newObservedControl()
			field := base.NewField(base.FieldConfig{Control: control, Check: func() error { return problem }})
			_ = field.Validate()
			tried := 0
			attempt := func() {
				for name, change := range changes(field) {
					tried++
					if failure, _ := configurationFailure(change).(error); !errors.Is(failure, scene.ErrBusy) {
						t.Errorf("%s ended with %v", name, failure)
					}
				}
			}
			if phase == "observation" {
				field.Element().ReadOnly(attempt)
			} else {
				control.Element().SetPaint(func(scene.Frame) { attempt() })
				scenetest.For(t).Mount(field).Draw(grid.NewSurface(20, 2).View())
			}
			if tried != len(changes(field)) || !errors.Is(field.Error(), problem) {
				t.Fatalf("%d refused changes left %v", tried, field.Error())
			}
		})
	}
}

// probingControl runs inspect whenever its revision is read.
type probingControl struct {
	*observedControl
	inspect func()
}

func (c *probingControl) Revision() uint64 {
	c.inspect()
	return 0
}

func TestReadingAnAnswerCannotChangeWhatHoldsIt(t *testing.T) {
	control := &probingControl{observedControl: newObservedControl(), inspect: func() {}}
	field := fieldOf(control)
	form := base.NewForm(base.FormConfig{Fields: []*base.Field{field}})
	reads := 0
	control.inspect = func() {
		reads++
		if failure, _ := configurationFailure(func() { form.SetTitle("changed") }).(error); !errors.Is(failure, scene.ErrBusy) {
			t.Errorf("reading the revision allowed a change: %v", failure)
		}
	}
	_, err := form.Submit()
	testcheck.NoError(t, err)
	if !form.Submission().Current || reads == 0 || form.Title() != "" {
		t.Fatalf("%d reads left the title %q", reads, form.Title())
	}
}

func TestAControlsOwnFeedbackStaysApartFromWhatTheCheckFound(t *testing.T) {
	missing, unavailable := errors.New("answer is required"), errors.New("clipboard unavailable")
	transport := &queuedClipboard{}
	editor := base.NewEditor(base.EditorConfig{Initial: "secret", Mask: "*", Clipboard: transport})
	field := base.NewField(base.FieldConfig{Label: "Password", Control: editor, Check: func() error { return missing }})
	form := base.NewForm(base.FormConfig{Fields: []*base.Field{field}})
	scenes := scenetest.For(t)
	root := scenes.Mount(form)
	_ = field.Validate()
	editor.Do(base.Paste)
	transport.receivers[0]("", unavailable)
	gridtest.RequireRows(t, scenes.Paint(21, form.HeightForWidth(21), form), []string{
		"Password.............", "******...............", "clipboard unavailable", "answer is required...",
	})
	node := observedNode(t, root.Root, editor.Element())
	if !node.State.Has(scene.StateInvalid) || node.Description != unavailable.Error()+"\n"+missing.Error() || !node.Sensitive || node.Value != "" {
		t.Fatalf("assistive clients are told %+v", node.Semantic)
	}
	before := editor.Cursor()
	for row := 2; row < 4; row++ {
		if root.Handle(input.Mouse{Pos: image.Pt(1, row), Action: input.MouseDown, Button: input.ButtonLeft}) || editor.Cursor() != before {
			t.Fatalf("a press on row %d of the feedback moved the caret", row)
		}
	}
	field.SetCheck(nil)
	if _, err := form.Submit(); err != nil {
		t.Fatalf("a failed paste held up the form: %v", err)
	}
	editor.Do(base.Paste)
	transport.receivers[1]("", nil)
	if node = observedNode(t, root.Root, editor.Element()); field.HeightForWidth(21) != 2 || node.State.Has(scene.StateInvalid) || node.Description != "" {
		t.Fatalf("settled feedback was left behind: %+v", node.Semantic)
	}
}

type heavyError [256]byte

func (*heavyError) Error() string { return "answer needs attention" }

func TestARevokedProblemIsReleased(t *testing.T) {
	var found weak.Pointer[heavyError]
	field := base.NewField(base.FieldConfig{Control: newObservedControl(), Check: func() error {
		problem := new(heavyError)
		found = weak.Make(problem)
		return problem
	}})
	if field.Validate() == nil {
		t.Fatal("the check found nothing")
	}
	field.InvalidateValidation()
	runtime.GC()
	if found.Value() != nil {
		t.Fatal("the field kept a problem it no longer reports")
	}
	runtime.KeepAlive(field)
}

func TestALookReachesEveryPartThatHasNoneOfItsOwn(t *testing.T) {
	theme := base.Look{Ellipsis: "form"}
	own := base.Look{Ellipsis: "own"}
	plain, dressed := base.NewEditor(base.EditorConfig{}), base.NewEditor(base.EditorConfig{Look: own})
	first, second := fieldOf(plain), base.NewField(base.FieldConfig{Control: base.NewEditor(base.EditorConfig{}), Look: own})
	third := fieldOf(dressed)
	form := base.NewForm(base.FormConfig{Fields: []*base.Field{first, second, third}, Look: theme})
	looks := func() []string {
		return []string{
			first.Look().Ellipsis, plain.Look().Ellipsis,
			second.Look().Ellipsis, second.Control().(base.Themed).LookSource().Look().Ellipsis,
			third.Look().Ellipsis, dressed.Look().Ellipsis,
		}
	}
	if got := looks(); !slices.Equal(got, []string{"form", "form", "own", "own", "form", "own"}) {
		t.Fatalf("looks in a form = %q", got)
	}
	changed := semanticOwner(t, form.Element()).Changes()
	form.SetLook(base.Look{Ellipsis: "next"})
	if got := looks(); !slices.Equal(got, []string{"next", "next", "own", "own", "next", "own"}) {
		t.Fatalf("looks after the form's changed = %q", got)
	}
	select {
	case <-changed:
	default:
		t.Fatal("a form's new look did not wake its scene")
	}
	form.Set(second)
	if got := looks(); !slices.Equal(got, []string{"", "", "own", "own", "", "own"}) {
		t.Fatalf("looks after leaving the form = %q", got)
	}
	base.NewForm(base.FormConfig{Fields: []*base.Field{first}, Look: theme})
	if got := looks(); got[0] != "form" || got[1] != "form" {
		t.Fatalf("looks in the next form = %q", got)
	}
}

func TestAFieldAsksInWordsWhatItsControlTakes(t *testing.T) {
	for _, test := range []struct {
		control base.Control
		asks    string
	}{
		{base.NewEditor(base.EditorConfig{}), "Answer"},
		{base.NewEditor(base.EditorConfig{Placeholder: "none"}), "Answer (none)"},
		{base.NewSlider(base.SliderConfig{Minimum: 1, Maximum: 9}), "Answer (1 to 9)"},
		{base.NewSelect(base.SelectConfig[string]{}), "Answer"},
		{base.NewSelect(base.SelectConfig[string]{Items: base.Options("fast", "good")}), "Answer: 1) fast 2) good"},
		{yesOrNo("yes", "no"), "Answer (yes/no)"},
		{base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("a", "b")}), "Answer: 1) a 2) b — several, separated by commas"},
	} {
		field := base.NewField(base.FieldConfig{Label: "Answer", Control: test.control})
		if question, ok := field.Ask(); !ok || question != test.asks {
			t.Errorf("%T asks %q, want %q", test.control, question, test.asks)
		}
	}
	silent := base.NewField(base.FieldConfig{Label: "Answer", Control: newObservedControl()})
	if question, ok := silent.Ask(); ok || question != "Answer" {
		t.Errorf("a control without words asks %q", question)
	}
	if err := silent.Reply("yes"); !errors.Is(err, base.ErrReplyUnavailable) {
		t.Errorf("a control without words took a reply: %v", err)
	}
}

// spokenControl is a control with one reply it takes and one it cannot.
type spokenControl struct {
	name           string
	control        base.Control
	taken, refused string
	answered       func() bool
}

func spokenControls() []spokenControl {
	line := base.NewEditor(base.EditorConfig{})
	number, bounded := base.NewSlider(base.SliderConfig{Maximum: 9}), base.NewSlider(base.SliderConfig{Maximum: 9})
	one := base.NewSelect(base.SelectConfig[string]{Items: base.Options("before", "after")})
	several := base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("before", "after")})
	limited := base.NewMultiSelect(base.MultiSelectConfig[string]{Items: base.Options("before", "after"), Limit: 1})
	sure := yesOrNo("yes", "no")
	return []spokenControl{
		{"line", line, "after", "", func() bool { return line.Text() == "after" }},
		{"number", number, " 4 ", "four", func() bool { return number.Value() == 4 }},
		{"number in bounds", bounded, "9", "10", func() bool { return bounded.Value() == 9 }},
		{"choice", one, "after", "missing", func() bool { return one.Value() == "after" }},
		{"several choices", several, "1, after", "1, missing", func() bool { return slices.Equal(several.Taken(), []string{"before", "after"}) }},
		{"choices in limits", limited, "after", "before, after", func() bool { return slices.Equal(limited.Taken(), []string{"after"}) }},
		{"yes or no", sure, "yes", "perhaps", sure.Value},
	}
}

func TestAReplyThatFailsItsCheckStaysToBeCorrected(t *testing.T) {
	problem := errors.New("not this one")
	for _, test := range spokenControls() {
		t.Run(test.name, func(t *testing.T) {
			field := base.NewField(base.FieldConfig{Control: test.control, Check: func() error { return problem }})
			err := field.Reply(test.taken)
			if !errors.Is(err, problem) || !errors.Is(field.Error(), problem) || !test.answered() {
				t.Fatalf("reply returned %v and the field shows %v", err, field.Error())
			}
			if errors.Is(err, base.ErrReplyUnavailable) || errors.Is(err, base.ErrValidationSuperseded) {
				t.Fatal("an answer the reader can correct was reported as final")
			}
		})
	}
}

func TestAReplyTheControlCannotTakeChangesNothing(t *testing.T) {
	problem := errors.New("found in the answer it has")
	for _, test := range spokenControls() {
		if test.refused == "" {
			continue
		}
		t.Run(test.name, func(t *testing.T) {
			checks := 0
			field := base.NewField(base.FieldConfig{Control: test.control, Check: func() error {
				checks++
				return problem
			}})
			testcheck.NoError(t, test.control.(base.Spoken).Reply(test.taken))
			_ = field.Validate()
			before := test.control.Revision()
			err := field.Reply(test.refused)
			if err == nil || errors.Is(err, base.ErrReplyUnavailable) {
				t.Fatalf("reply returned %v, want one the reader can correct", err)
			}
			if !test.answered() || test.control.Revision() != before || checks != 1 || !errors.Is(field.Error(), problem) {
				t.Fatalf("a refused reply left revision %d, %d checks and %v", test.control.Revision(), checks, field.Error())
			}
		})
	}
}

func TestAReplyItsOwnerDoesNotTakeCannotBeRepeated(t *testing.T) {
	problem := errors.New("not saved")
	for _, test := range []struct {
		name  string
		owner *base.Value[int]
		err   error
		value int
	}{
		{"refused", deciding(scene.Unchanged, problem), problem, 0},
		{"declined", deciding(scene.Unchanged, nil), nil, 0},
		{"started", deciding(scene.Started, nil), base.ErrValuePending, 0},
		{"accepted with a problem", deciding(scene.Applied, problem), problem, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			checks := 0
			field := base.NewField(base.FieldConfig{
				Control: base.NewSlider(base.SliderConfig{Owner: test.owner, Maximum: 9}),
				Check:   func() error { checks++; return nil },
			})
			err := field.Reply("1")
			if !errors.Is(err, base.ErrReplyUnavailable) || test.err != nil && !errors.Is(err, test.err) {
				t.Fatalf("reply returned %v", err)
			}
			if checks != 0 || test.owner.Get() != test.value {
				t.Fatalf("%d checks ran on %d, which nobody replied with", checks, test.owner.Get())
			}
			test.owner.Set(1)
			if err := field.Reply("1"); err != nil || checks != 1 {
				t.Fatalf("a reply that names the value in force: %v after %d checks", err, checks)
			}
		})
	}
}
