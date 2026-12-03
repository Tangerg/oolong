package base

import (
	"context"
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/puritytest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestLayoutAndDrawAreObservationallyPure(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)
	puritytest.Run(t, headlessDrawPurityCases(scenes))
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
		caret           Caret
		elements        []Element
	}{e.Text(), e.Selected(), e.Revision(), e.Cursor(), e.Elements()}
}

func headlessDrawPurityCases(scenes *scenetest.Scope) []puritytest.Case {
	var cases []puritytest.Case
	field := NewText(TextConfig{Initial: "seed", Label: "name"})
	field.editor.MoveLeft()
	cases = append(cases, puritytest.Widget(scenes, "Text", field, func() any { return meaningOfEditor(field.editor) }))
	one := NewSelect(SelectConfig[string]{Same: Equal[string], Options: Options("one", "two", "three"), Initial: "two"})
	cases = append(cases, puritytest.Widget(scenes, "Select", one, func() any {
		return struct {
			value    string
			revision uint64
		}{chosenValue(one), one.Revision()}
	}))
	many := NewMultiSelect(MultiSelectConfig[string]{Same: Equal[string], Options: Options("one", "two"), Initial: []string{"two"}})
	cases = append(cases, puritytest.Widget(scenes, "MultiSelect", many, func() any {
		return struct {
			value    []string
			revision uint64
		}{many.Taken(), many.Revision()}
	}))
	confirm := NewConfirm(ConfirmConfig{Initial: true})
	cases = append(cases, puritytest.Widget(scenes, "Confirm", confirm, func() any {
		return struct {
			value    bool
			revision uint64
		}{confirm.Answer(), confirm.Revision()}
	}))
	completion := NewCompletion(CompletionConfig{MaxRows: 2})
	completion.Offer(Token{Start: 1, End: 3, Query: "tw"}, []Candidate{{Text: "two"}, {Text: "twelve"}})
	completion.Do(SelectNext)
	cases = append(cases, puritytest.Widget(scenes, "Completion", completion, func() any { current, _ := completion.Current(); return current }))
	list := NewList(ListConfig[string]{Row: func(v grid.View, _ int, item string, _ bool) { v.Text(0, 0, item, grid.Style{}) }})
	list.SetItems([]string{"one", "two", "three"})
	list.Select(1)
	cases = append(cases, puritytest.Widget(scenes, "List", list, func() any {
		return struct {
			selected  int
			geometry  scrollGeometry
			following bool
		}{list.Selected(), list.scroll.current, list.scroll.following}
	}))
	settings := NewSettings(SettingsConfig[string]{
		Change: func(context.Context, int, string, keymap.Action) (scene.ActionResult[bool], error) {
			return scene.ActionResult[bool]{Value: true}, errors.New("setting unavailable")
		},
	})
	settings.SetItems([]string{"volume", "theme"})
	settings.SetRow(list.Row())
	settings.Do(Increase)
	cases = append(cases, puritytest.Widget(scenes, "Settings", settings, func() any {
		return struct {
			selected int
			feedback requestFeedback
		}{settings.Selected(), settings.feedback}
	}))
	tree := NewTree(TreeConfig[string]{Nodes: []Node[string]{{Item: "root", Children: []Node[string]{{Item: "leaf"}}}}})
	tree.Open(0)
	tree.Select(1)
	cases = append(cases, puritytest.Widget(scenes, "Tree", tree, func() any { return tree.Rows() }))
	editor := NewEditor(EditorConfig{Initial: "one two"})
	editor.KillToStart()
	editor.Undo()
	editor.MoveLeft()
	editor.Anchor()
	editor.MoveWordLeft()
	cases = append(cases, puritytest.Widget(scenes, "Editor", editor, func() any { return meaningOfEditor(editor) }))
	filter := &Filter[string]{}
	filter.SetItems([]string{"alpha", "beta", "alphabet"}, func(item string) string { return item })
	filter.SetPattern("alp")
	filter.Select(1)
	cases = append(cases, puritytest.Widget(scenes, "Filter", filter, func() any {
		return struct {
			pattern  string
			selected int
		}{filter.Pattern(), filter.Selected()}
	}))
	formField := NewText(TextConfig{Initial: "value"})
	form := NewForm(FormConfig{Fields: []Field{formField}})
	cases = append(cases, puritytest.Widget(scenes, "Form", form, func() any {
		return struct {
			value      string
			submission Submission
		}{formField.Text(), form.Submission()}
	}))
	viewport := NewViewport(ViewportConfig{Content: scenes.Element(&purityWidget{text: "tall", height: 8})})
	cases = append(cases, puritytest.Widget(scenes, "Viewport", viewport, func() any { return viewport.scroll.current }))
	tabs := NewTabs(TabsConfig{Items: []Tab{{Key: "a", Title: "one", Content: scenes.Element(&purityWidget{text: "pane"})}, {Key: "b", Title: "two", Content: scenes.Element(&purityWidget{text: "other"})}}})
	cases = append(cases, puritytest.Widget(scenes, "Tabs", tabs, func() any { return tabs.Selected() }))
	button := NewButton(ButtonConfig{Label: "activate", Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
		return scene.ActionResult[struct{}]{State: scene.Applied}, nil
	}})
	cases = append(cases, puritytest.Widget(scenes, "Button", button, func() any { return button.Label() }))
	return cases
}
