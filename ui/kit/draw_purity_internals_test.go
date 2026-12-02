package kit

import (
	"context"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/diff"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/puritytest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestLayoutAndDrawAreObservationallyPure(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)
	puritytest.Run(t, kitDrawPurityCases(scenes))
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
		placeholder: editor.Placeholder(), keys: editor.Keys(), clipboard: editor.Clipboard(),
		maxRows: editor.MaxRows(), singleLine: editor.SingleLine(), mask: editor.Mask(),
		gutter: editor.Gutter(), cursor: editor.CursorStyle(),
	}
}

func kitDrawPurityCases(scenes *scenetest.Scope) []puritytest.Case {
	var cases []puritytest.Case

	box := Box{Glyphs: ASCII(), Padding: layout.Uniform(1), Title: "box"}
	cases = append(cases, puritytest.Case{
		Receiver: "Box", Width: 16, Height: 4,
		Draw: func(view grid.View) { box.Draw(view) },
	})

	cell := LabelCell(Label{Text: "cell"})
	cases = append(cases, puritytest.Case{
		Receiver: "Cell", Width: 8, Height: 1,
		Draw: func(view grid.View) { cell.Draw(view, grid.Style{}) }, Measure: cell.HeightForWidth,
	})

	help := Help{Show: []keymap.Action{"accept"}}
	cases = append(cases, puritytest.Case{
		Receiver: "Help", Width: 16, Height: 1, Draw: help.Draw, Measure: help.HeightForWidth,
	})

	imageView := Image{Alt: "unavailable"}
	cases = append(cases, puritytest.Case{
		Receiver: "Image", Width: 16, Height: 1, Draw: imageView.Draw, Measure: imageView.HeightForWidth,
	})

	label := Label{Text: "label", Ellipsis: "…"}
	cases = append(cases, puritytest.Case{
		Receiver: "Label", Width: 8, Height: 1, Draw: label.Draw, Measure: label.HeightForWidth,
	})

	split := Split{Start: text.Of("working on it", grid.Style{}), End: text.Of("2s", grid.Style{}), Ellipsis: "…"}
	cases = append(cases, puritytest.Case{
		Receiver: "Split", Width: 10, Height: 1, Draw: split.Draw, Measure: split.HeightForWidth,
		State: func() any { return split },
	})

	numbers := LineNumbers{Separator: "│"}
	rows := []text.Row{{Content: text.Of("one", grid.Style{}), SourceLine: 1}, {Content: text.Of("two", grid.Style{}), SourceLine: 2}}
	cases = append(cases, puritytest.Case{
		Receiver: "LineNumbers", Width: 4, Height: 2,
		Draw: func(view grid.View) { numbers.Draw(view, rows) },
	})

	entry := Entry{Label: "source", Body: NewParagraph("passive content", grid.Style{})}
	cases = append(cases, puritytest.Case{
		Receiver: "Entry", Width: 16, Height: 4, Draw: entry.Draw, Measure: entry.HeightForWidth,
	})

	wrapped := NewParagraph("a body that wraps", grid.Style{})
	indent := Indent{Body: wrapped, Left: 2}
	gap := Gap(1)
	stack := Stack{label, indent, gap}
	cases = append(cases,
		puritytest.Case{Receiver: "Indent", Width: 8, Height: 4, Draw: indent.Draw, Measure: indent.HeightForWidth, State: func() any { return wrapped.Lines() }},
		puritytest.Case{Receiver: "Gap", Width: 8, Height: 1, Draw: gap.Draw, Measure: gap.HeightForWidth},
		puritytest.Case{Receiver: "Stack", Width: 8, Height: 6, Draw: stack.Draw, Measure: stack.HeightForWidth, State: func() any { return wrapped.Lines() }},
	)
	framed := Framed{Box: Box{Glyphs: Unicode(), Padding: layout.Symmetric(0, 1)}, Body: wrapped}
	disclosure := Disclosure{Glyphs: Unicode(), Summary: split, Details: wrapped, Open: true}
	cases = append(cases,
		puritytest.Case{Receiver: "Framed", Width: 12, Height: 5, Draw: framed.Draw, Measure: framed.HeightForWidth, State: func() any { return wrapped.Lines() }},
		puritytest.Case{Receiver: "Disclosure", Width: 12, Height: 4, Draw: disclosure.Draw, Measure: disclosure.HeightForWidth, State: func() any { return wrapped.Lines() }},
	)

	overlay := Overlay{Width: 8, Height: 2}
	cases = append(cases, puritytest.Case{
		Receiver: "Overlay", Width: 16, Height: 4,
		Draw: func(view grid.View) { overlay.Draw(view) },
	})

	palette := Palette{Empty: "nothing found"}
	cases = append(cases, puritytest.Case{
		Receiver: "Palette", Width: 16, Height: 2, Draw: palette.Draw, Measure: palette.HeightForWidth,
	})

	progress := Progress{Glyphs: ASCII(), Done: 1, Total: 3, Label: "work", Percent: true}
	cases = append(cases, puritytest.Case{
		Receiver: "Progress", Width: 20, Height: 1, Draw: progress.Draw, Measure: progress.HeightForWidth,
	})

	sparkline := Sparkline{Glyphs: Unicode(), Values: []float64{1, 3, 2}}
	cases = append(cases, puritytest.Case{
		Receiver: "Sparkline", Width: 8, Height: 1, Draw: sparkline.Draw, Measure: sparkline.HeightForWidth,
	})

	barChart := BarChart{
		Glyphs: ASCII(),
		Bars:   []Bar{{Label: "one", Value: 1}, {Label: "two", Value: 2}},
	}
	cases = append(cases, puritytest.Case{
		Receiver: "BarChart", Width: 16, Height: 2, Draw: barChart.Draw, Measure: barChart.HeightForWidth,
	})

	meter := bar{fraction: 0.5, glyphs: Unicode()}
	cases = append(cases, puritytest.Case{
		Receiver: "bar", Width: 8, Height: 1, Draw: meter.Draw,
	})

	scrollbar := Scrollbar{Total: 20, Window: 5, Offset: 4, Glyphs: ASCII()}
	cases = append(cases, puritytest.Case{
		Receiver: "Scrollbar", Width: 1, Height: 5, Draw: scrollbar.Draw,
	})

	table := Table{
		Columns: []Column{{Title: "name"}}, Rows: 1, Header: true,
		Cell: func(int, int) Cell { return LabelCell(Label{Text: "value"}) },
	}
	cases = append(cases, puritytest.Case{
		Receiver: "Table", Width: 12, Height: 2, Draw: table.Draw, Measure: table.HeightForWidth,
	})

	diffView := NewDiff(DiffConfig{Theme: Dark(), Glyphs: Unicode(), Hunks: []diff.Hunk{{
		Lines: diff.Script{{Kind: diff.Added, Text: "one two three"}},
	}}})

	diffView.SetNumbers(true)
	cases = append(cases, puritytest.Case{
		Receiver: "*Diff", Width: 10, Height: 3,
		Draw: diffView.Draw, Measure: diffView.HeightForWidth,
		State: func() any {
			return struct {
				hunks   []diff.Hunk
				theme   Theme
				glyphs  Glyphs
				numbers bool
			}{diffView.Hunks(), diffView.theme, diffView.glyphs, diffView.numbers}
		},
	})

	panelBody := &base.Editor{}
	panelBody.Insert("body")

	panel := NewPanel(PanelConfig{Box: Box{Glyphs: Unicode()}, Content: panelBody.Element()})
	panelBox := panel.Box()
	panelBox.Title = "panel"
	panel.SetBox(panelBox)
	cases = append(cases, puritytest.Widget(scenes, "*Panel", panel, func() any {
		return meaningOfEditor(panelBody)
	}))

	firstPane := &base.Editor{}
	firstPane.Insert("first")
	secondPane := &base.Editor{}
	secondPane.Insert("second")
	tabs := NewTabs(TabsConfig{Behavior: base.TabsConfig{Items: []base.Tab{
		{Title: "first", Content: firstPane.Element()},
		{Title: "second", Content: secondPane.Element()},
	}}, Glyphs: Unicode()})
	tabs.Controller().Select(1)
	scenes.Focus(tabs, true)
	cases = append(cases, puritytest.Widget(scenes, "*Tabs", tabs, func() any {
		return struct {
			selected int
			first    editorMeaning
			second   editorMeaning
		}{tabs.Controller().Selected(), meaningOfEditor(firstPane), meaningOfEditor(secondPane)}
	}))

	input := NewInput(InputConfig{Behavior: base.TextConfig{Label: "name", Initial: "你好"}})
	cases = append(cases, puritytest.Widget(scenes, "*Input", input, func() any {
		return struct {
			text     string
			revision uint64
		}{input.Controller().Text(), input.Controller().Revision()}
	}))

	button := NewButton(ButtonConfig{Behavior: base.ButtonConfig{Label: "save"}})
	cases = append(cases, puritytest.Widget(scenes, "*Button", button, func() any { return button.Controller().Label() }))

	slider := NewSlider(SliderConfig{Behavior: base.SliderConfig{Maximum: 10, Label: "speed"}, Glyphs: Unicode()})
	slider.Controller().Set(4)
	scenes.Focus(slider, true)
	cases = append(cases, puritytest.Widget(scenes, "*Slider", slider, func() any {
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
	cases = append(cases, puritytest.Widget(scenes, "*Settings", settings, func() any {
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
	cases = append(cases, puritytest.Widget(scenes, "*Transcript", transcript, func() any {
		return struct {
			length int
			offset int
		}{content.Len(), content.Scroll().Offset()}
	}))

	spinner := &Spinner{Glyphs: Glyphs{Spinner: []string{"a", "b"}}, Label: "working", frame: 1}
	cases = append(cases, puritytest.Case{
		Receiver: "*Spinner", Width: 24, Height: 1,
		Draw: func(view grid.View) { spinner.Draw(view) }, Measure: spinner.HeightForWidth,
		State: func() any {
			return struct {
				frame  int
				label  string
				frames []string
			}{spinner.frame, spinner.Label, slices.Clone(spinner.Glyphs.Spinner)}
		},
	})

	editor := NewEditor(EditorConfig{Behavior: base.EditorConfig{MaxRows: 3}, Prompt: "> "})
	editor.Controller().SetPlaceholder("say something")
	editor.Controller().SetText("hello")
	editor.Controller().MoveLeft()
	scenes.Focus(editor, true)
	cases = append(cases, puritytest.Widget(scenes, "*Editor", editor, func() any {
		return meaningOfEditor(editor.Controller())
	}))

	paragraph := NewParagraph("one two three four", grid.Style{})
	paragraph.Indent = 1
	cases = append(cases, puritytest.Case{
		Receiver: "*Paragraph", Width: 10, Height: 3,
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
	cases = append(cases, puritytest.Case{
		Receiver: "*Code", Width: 18, Height: 3,
		Draw: code.Draw, Measure: code.HeightForWidth,
		State: func() any {
			return code.Lines()
		},
	})

	formField := base.NewText(base.TextConfig{Label: "field", Initial: "answer"})
	form := NewForm(FormConfig{Behavior: base.FormConfig{Fields: []base.Field{formField}, Title: "form"}})
	cases = append(cases, puritytest.Widget(scenes, "*Form", form, func() any {
		return struct {
			value      string
			revision   uint64
			submission base.Submission
		}{formField.Text(), formField.Revision(), form.Controller().Submission()}
	}))

	status := &Status{Glyphs: ASCII(), Label: "working", Elapsed: "2s"}
	status.Tick()
	cases = append(cases, puritytest.Case{
		Receiver: "*Status", Width: 24, Height: 1,
		Draw: func(view grid.View) { status.Draw(view) }, Measure: status.HeightForWidth,
		State: func() any {
			return struct {
				doing, elapsed string
				frame          int
				frames         []string
			}{status.Label, status.Elapsed, status.frame, slices.Clone(status.Glyphs.Spinner)}
		},
	})

	tree := NewTree(TreeConfig[string]{Behavior: base.TreeConfig[string]{Nodes: []base.Node[string]{{Item: "root", Children: []base.Node[string]{{Item: "leaf"}}}}}, Text: func(item string) string { return item }, Indent: 2})
	tree.Controller().Open(0)
	tree.Controller().Select(1)
	cases = append(cases, puritytest.Widget(scenes, "*Tree", tree, func() any {
		return struct {
			selected int
			rows     []base.Shown[string]
		}{tree.Controller().Selected(), tree.Controller().Rows()}
	}))

	return cases
}
