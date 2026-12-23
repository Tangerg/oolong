package base

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/uitest/drawtest"
)

func TestLayoutAndDrawAreObservationallyPure(t *testing.T) {
	scenes := scenetest.For(t)
	drawtest.Run(t, headlessDrawPurityCases(scenes))
}

type purityWidget struct {
	text    string
	height  int
	focused bool
}

func (w *purityWidget) Draw(frame scene.Frame) {
	frame.Text(0, 0, w.text, grid.Style{})
}

func (w *purityWidget) HeightForWidth(int) int { return max(w.height, 1) }

func (w *purityWidget) Focus(has bool) { w.focused = has }

func (*purityWidget) Handle(input.Event) bool { return false }

func meaningOfEditor(e *Editor) any {
	return struct {
		text, selection string
		revision        uint64
		caret           text.Position
		elements        []Element
	}{e.Text(), e.Selected(), e.Revision(), e.Cursor(), e.Elements()}
}

func headlessDrawPurityCases(scenes *scenetest.Scope) []drawtest.Case {
	var cases []drawtest.Case
	line := NewEditor(EditorConfig{Initial: "seed", SingleLine: true})
	line.MoveLeft()
	field := NewField(FieldConfig{Label: "name", Control: line, Check: func() error { return errors.New("not a name") }})
	_ = field.Validate()
	cases = append(cases, scenes.DrawCase("Field", field, func() any {
		return struct {
			answer  any
			checked fieldCheck
		}{meaningOfEditor(line), *field.checked}
	}))
	one := NewSelect(SelectConfig[string]{Items: Options("one", "two", "three"), Initial: "two"})
	cases = append(cases, scenes.DrawCase("Select", one, func() any {
		return struct {
			value    string
			revision uint64
		}{one.Value(), one.Revision()}
	}))
	many := NewMultiSelect(MultiSelectConfig[string]{Items: Options("one", "two"), Initial: []string{"two"}})
	cases = append(cases, scenes.DrawCase("MultiSelect", many, func() any {
		return struct {
			value    []string
			revision uint64
		}{many.Taken(), many.Revision()}
	}))
	confirm := NewSelect(SelectConfig[bool]{Axis: layout.Across, Items: YesNo("yes", "no"), Initial: true})
	cases = append(cases, scenes.DrawCase("Select across", confirm, func() any {
		return struct {
			value    bool
			revision uint64
		}{confirm.Value(), confirm.Revision()}
	}))
	slider := NewSlider(SliderConfig{Initial: 3, Maximum: 9})
	cases = append(cases, scenes.DrawCase("Slider", slider, func() any {
		return struct {
			value    int
			revision uint64
		}{slider.Value(), slider.Revision()}
	}))
	completion := NewCompletion(CompletionConfig{MaxRows: 2})
	completion.Offer(Token{Start: 1, End: 3, Query: "tw"}, []Candidate{{Text: "two"}, {Text: "twelve"}})
	completion.Do(SelectNext)
	cases = append(cases, scenes.DrawCase("Completion", completion, func() any { current, _ := completion.Current(); return current }))
	read := func(item string) string { return item }
	list := NewList(ListConfig[string]{
		Items: []string{"alpha", "beta", "alphabet"}, Text: read, SortColumns: []func(string, string) int{strings.Compare},
		Act: func(context.Context, string, keymap.Action) (scene.ActionState, error) {
			return scene.Unchanged, errors.New("item unavailable")
		},
	})
	list.SetPattern("alp")
	list.SortBy(0)
	list.Select(1)
	list.Do(Activate)
	cases = append(cases, scenes.DrawCase("List", list, func() any {
		return struct {
			pattern  string
			order    []int
			selected int
			reading  scrollIntent
			feedback requestFeedback
		}{list.Pattern(), list.order, list.Selected(), *list.scroll.intent, list.feedback}
	}))
	tree := NewTree(TreeConfig[string]{Items: []string{"root", " leaf"}, Text: read, Depth: func(item string) int { return strings.Count(item, " ") }})
	tree.Open(0)
	tree.Select(1)
	cases = append(cases, scenes.DrawCase("Tree", tree, func() any {
		return struct {
			nodes    []treeNode
			order    []int
			selected int
		}{tree.nodes, tree.order, tree.Selected()}
	}))
	editor := NewEditor(EditorConfig{Initial: "one two"})
	editor.KillToStart()
	editor.Undo()
	editor.MoveLeft()
	editor.Anchor()
	editor.MoveWordLeft()
	cases = append(cases, scenes.DrawCase("Editor", editor, func() any { return meaningOfEditor(editor) }))
	answer := NewEditor(EditorConfig{Initial: "value"})
	form := NewForm(FormConfig{Fields: []*Field{NewField(FieldConfig{Control: answer})}})
	cases = append(cases, scenes.DrawCase("Form", form, func() any {
		return struct {
			value      string
			submission Submission
		}{answer.Text(), form.Submission()}
	}))
	viewport := NewViewport(ViewportConfig{Content: scenes.Element(&purityWidget{text: "tall", height: 8})})
	cases = append(cases, scenes.DrawCase("Viewport", viewport, func() any { return viewport.scroll.intent }))
	tabs := NewTabs(TabsConfig{Items: []Tab{{Key: "a", Title: "one", Content: scenes.Element(&purityWidget{text: "pane"})}, {Key: "b", Title: "two", Content: scenes.Element(&purityWidget{text: "other"})}}})
	cases = append(cases, scenes.DrawCase("Tabs", tabs, func() any { return tabs.Selected() }))
	button := NewButton(ButtonConfig{Label: "activate", Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
		return scene.ActionResult[struct{}]{State: scene.Applied}, nil
	}})
	cases = append(cases, scenes.DrawCase("Button", button, func() any { return button.Label() }))
	return cases
}
