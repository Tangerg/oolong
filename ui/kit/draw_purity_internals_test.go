package kit

import (
	"context"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/diff"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/uitest/drawtest"
)

func TestLayoutAndDrawAreObservationallyPure(t *testing.T) {
	scenes := scenetest.For(t)
	drawtest.Run(t, kitDrawPurityCases(scenes))
}

type purityBlock struct {
	text   string
	height int
}

func (b *purityBlock) Draw(view grid.View) { view.Text(0, 0, b.text, grid.Style{}) }

func (b *purityBlock) HeightForWidth(int) int { return max(b.height, 1) }

type editorMeaning struct {
	text         string
	line, column int
	selection    string
	look         base.Look
	placeholder  string
	keys         *keymap.Map
	clipboard    base.Clipboard
	maxRows      int
	singleLine   bool
	mask         string
	gutter       base.RowGutter
	cursor       grid.CursorStyle
}

func meaningOfEditor(editor *base.Editor) editorMeaning {
	line, column := editor.Cursor().Line, editor.Cursor().Byte
	return editorMeaning{
		text: editor.Text(), line: line, column: column,
		selection: editor.Selected(), look: editor.Look(),
		placeholder: editor.Placeholder(), keys: editor.Bindings().Map(), clipboard: editor.Clipboard(),
		maxRows: editor.MaxRows(), singleLine: editor.SingleLine(), mask: editor.Mask(),
		gutter: editor.Gutter(), cursor: editor.CursorStyle(),
	}
}

func kitDrawPurityCases(scenes *scenetest.Scope) []drawtest.Case {
	var cases []drawtest.Case

	diffView := NewDiff(DiffConfig{Theme: Dark(Unicode()), Hunks: []diff.Hunk{{
		Lines: diff.Script{{Kind: diff.Added, Text: "one two three"}},
	}}})

	diffView.SetNumbers(true)
	cases = append(cases, drawtest.Case{
		Name: "Diff", Width: 10, Height: 3,
		Draw: diffView.Draw, Measure: diffView.HeightForWidth,
		State: func() any { return diffView.Hunks() },
	})

	panelBody := base.NewEditor(base.EditorConfig{})
	panelBody.Insert("body")

	panel := NewPanel(PanelConfig{Scope: Theme{Glyphs: Unicode()}.Scope(), Content: panelBody.Element()})
	panel.SetFrame(Frame{Title: "panel"})
	cases = append(cases, scenes.DrawCase("Panel", panel, func() any {
		return meaningOfEditor(panelBody)
	}))

	firstPane := base.NewEditor(base.EditorConfig{})
	firstPane.Insert("first")
	secondPane := base.NewEditor(base.EditorConfig{})
	secondPane.Insert("second")
	tabs := NewTabs(TabsConfig{Behavior: base.TabsConfig{Items: []base.Tab{
		{Title: "first", Content: firstPane.Element()},
		{Title: "second", Content: secondPane.Element()},
	}}, Scope: Theme{Glyphs: Unicode()}.Scope()})
	tabs.Controller().Select(1)
	scenes.Focus(tabs, true)
	cases = append(cases, scenes.DrawCase("Tabs", tabs, func() any {
		return struct {
			selected int
			first    editorMeaning
			second   editorMeaning
		}{tabs.Controller().Selected(), meaningOfEditor(firstPane), meaningOfEditor(secondPane)}
	}))

	input := NewInput(InputConfig{Behavior: base.TextConfig{Label: "name", Initial: "你好"}})
	cases = append(cases, scenes.DrawCase("Input", input, func() any {
		return struct {
			text     string
			revision uint64
		}{input.Controller().Text(), input.Controller().Revision()}
	}))

	button := NewButton(ButtonConfig{Behavior: base.ButtonConfig{Label: "save"}})
	cases = append(cases, scenes.DrawCase("Button", button, func() any { return button.Controller().Label() }))

	slider := NewSlider(SliderConfig{Behavior: base.SliderConfig{Maximum: 10, Label: "speed"}, Scope: Theme{Glyphs: Unicode()}.Scope()})
	slider.Controller().Set(4)
	scenes.Focus(slider, true)
	cases = append(cases, scenes.DrawCase("Slider", slider, func() any {
		return slider.Controller().Value()
	}))

	settingValues := []string{"dark", "on"}
	settingChanges := 0
	settings := NewSettings(SettingsConfig[int]{
		Behavior: base.SettingsConfig[int]{Items: []int{0, 1}, Change: func(context.Context, int, int, keymap.Action) (scene.ActionResult[bool], error) {
			settingChanges++
			return scene.ActionResult[bool]{State: scene.Applied, Value: true}, nil
		}},
		Label: func(index int) string { return []string{"theme", "wrap"}[index] },
		Value: func(index int) string { return settingValues[index] },
	})
	settings.Controller().Select(1)
	cases = append(cases, scenes.DrawCase("Settings", settings, func() any {
		return struct {
			selected int
			values   []string
			changes  int
		}{settings.Controller().Selected(), slices.Clone(settingValues), settingChanges}
	}))

	transcript := NewTranscript(TranscriptConfig{})
	content := transcript.Controller()
	_, _ = content.Add(&purityBlock{text: "retained", height: 2})
	scenes.Mount(transcript).Draw(grid.NewSurface(24, 6).View())
	cases = append(cases, scenes.DrawCase("Transcript", transcript, func() any {
		return struct {
			length int
			offset int
		}{content.Len(), content.Scroll().Offset()}
	}))

	spinner := &Spinner{Theme: Theme{Glyphs: Glyphs{Spinner: "ab"}}, Label: "working", frame: 1}
	cases = append(cases, drawtest.Case{
		Name: "Spinner", Width: 24, Height: 1,
		Draw: func(view grid.View) { spinner.Draw(view) }, Measure: spinner.HeightForWidth,
		State: func() any {
			return struct {
				frame  int
				label  string
				frames string
			}{spinner.frame, spinner.Label, spinner.Theme.Glyphs.Spinner}
		},
	})

	editor := NewEditor(EditorConfig{Behavior: base.EditorConfig{MaxRows: 3}, Prompt: func(Glyphs) string { return "> " }})
	editor.Controller().SetPlaceholder("say something")
	editor.Controller().SetText("hello")
	editor.Controller().MoveLeft()
	scenes.Focus(editor, true)
	cases = append(cases, scenes.DrawCase("Editor", editor, func() any {
		return meaningOfEditor(editor.Controller())
	}))

	paragraph := NewParagraph("one two three four", grid.Style{})
	paragraph.Indent = 1
	cases = append(cases, drawtest.Case{
		Name: "Paragraph", Width: 10, Height: 3,
		Draw: func(view grid.View) { paragraph.Draw(view) }, Measure: paragraph.HeightForWidth,
		State: func() any {
			return struct {
				lines         any
				indent, limit int
				links         bool
			}{paragraph.Lines(), paragraph.Indent, paragraph.MaxRows, paragraph.linkConfig.Enabled}
		},
	})

	code := NewCode([]text.Line{
		text.Of("package main", grid.Style{}),
		text.Of("func main() {}", grid.Style{}),
	})
	code.Gutter = LineNumbers{}
	cases = append(cases, drawtest.Case{
		Name: "Code", Width: 18, Height: 3,
		Draw: code.Draw, Measure: code.HeightForWidth,
		State: func() any {
			return code.Lines()
		},
	})

	formField := base.NewText(base.TextConfig{Label: "field", Initial: "answer"})
	form := NewForm(FormConfig{Behavior: base.FormConfig{Fields: []base.Field{formField}, Title: "form"}})
	cases = append(cases, scenes.DrawCase("Form", form, func() any {
		return struct {
			value      string
			revision   uint64
			submission base.Submission
		}{formField.Text(), formField.Revision(), form.Controller().Submission()}
	}))

	status := &Status{Theme: Theme{Glyphs: ASCII()}, Label: "working", Elapsed: "2s"}
	status.Tick()
	cases = append(cases, drawtest.Case{
		Name: "Status", Width: 24, Height: 1,
		Draw: func(view grid.View) { status.Draw(view) }, Measure: status.HeightForWidth,
		State: func() any {
			return struct {
				doing, elapsed string
				frame          int
				frames         string
			}{status.Label, status.Elapsed, status.frame, status.Theme.Glyphs.Spinner}
		},
	})

	tree := NewTree(TreeConfig[string]{Behavior: base.TreeConfig[string]{Nodes: []base.Node[string]{{Item: "root", Children: []base.Node[string]{{Item: "leaf"}}}}}, Text: func(item string) string { return item }, Indent: 2})
	tree.Controller().Open(0)
	tree.Controller().Select(1)
	cases = append(cases, scenes.DrawCase("Tree", tree, func() any {
		return struct {
			selected int
			rows     []base.Shown[string]
		}{tree.Controller().Selected(), tree.Controller().Rows()}
	}))

	return cases
}
