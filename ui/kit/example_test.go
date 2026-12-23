package kit_test

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/diff"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

// show draws something into a surface and prints it, so an example can state what
// appears rather than what was called.
func show(w, h int, draw func(grid.View)) {
	s := grid.NewSurface(w, h)
	draw(s.View())
	for y := range h {
		var line strings.Builder
		for x := range w {
			c := gridtest.CellAt(s, x, y)
			switch {
			case c.Width() == 0:
			case c.Content() == "":
				line.WriteString(" ")
			default:
				line.WriteString(c.Content())
			}
		}
		fmt.Printf("|%s|\n", line.String())
	}
}

func showWidget(scenes *scenetest.Scope, w, h int, widget any) {
	show(w, h, scenes.Mount(widget).Draw)
}

func ExampleEditor() {
	scenes := scenetest.New()
	defer scenes.Close()

	c := kit.NewEditor(kit.EditorConfig{Prompt: prompt("› ")})
	c.Controller().SetPlaceholder("Ask something")
	showWidget(scenes, 28, c.HeightForWidth(28), c)

	// Output:
	// |› Ask something             |
}

func ExampleHelp() {
	scenes := scenetest.New()
	defer scenes.Close()

	// Sending is the program's action, so its key stands around the field rather than in
	// the field's own map. The help row reads both and is told neither a second time.
	field := base.NewEditor(base.EditorConfig{})
	keys := &keymap.Map{}
	keys.Bind("send", input.Chord{Code: input.Enter})
	shortcuts := base.NewShortcuts(base.ShortcutsConfig{Content: field.Element(), Keys: keys, Do: func(keymap.Action) bool {
		fmt.Println("sent", field.Text())
		return true
	}})
	for _, r := range "hello" {
		scenes.Mount(shortcuts).Handle(input.Key{Rune: r})
	}
	scenes.Mount(shortcuts).Handle(input.Key{Code: input.Enter})
	help := kit.Help{
		Keys: kit.KeySources{field.Bindings(), shortcuts.Bindings()},
		Show: []keymap.Action{"send", base.InsertNewline},
	}
	show(31, help.HeightForWidth(31), help.Draw)

	// Output:
	// sent hello
	// |enter send  alt+enter newline  |
}

func ExampleEditor_typing() {
	scenes := scenetest.New()
	defer scenes.Close()

	c := kit.NewEditor(kit.EditorConfig{})
	c.SetPrompt(prompt("› "))
	for _, r := range "hello" {
		scenes.Mount(c).Handle(input.Key{Code: input.Character, Rune: r})
	}
	fmt.Println(c.Controller().Text())
	showWidget(scenes, 12, 1, c)

	// Output:
	// hello
	// |› hello     |
}

// A command palette is a picker over the registry: Commands ranks and marks the rows,
// PaintCandidate shows them, and the footer has the words for finding nothing.
func ExampleNewPicker_commands() {
	scenes := scenetest.New()
	defer scenes.Close()

	var commands base.Commands[func()]
	commands.Add(base.Command{Name: "open", Title: "open a file"}, func() { fmt.Println("opening") })
	commands.Add(base.Command{Name: "close", Title: "close this pane and its files"}, func() { fmt.Println("closing") })

	var palette *base.Picker[base.Candidate]
	palette = kit.NewPicker(kit.PickerConfig[base.Candidate]{
		Scope: kit.Dark(kit.ASCII()).Scope(), Placeholder: "command",
		List: base.ListConfig[base.Candidate]{
			Text: base.Candidate.DisplayLabel, Row: base.PaintCandidate,
			Act: func(_ context.Context, row base.Candidate, _ keymap.Action) (scene.ActionState, error) {
				if _, run, ok := commands.Lookup(row.Text); ok {
					run()
				}
				return scene.Applied, nil
			},
		},
		Source: func(_ context.Context, query string, deliver func(base.Matches[base.Candidate])) {
			deliver(base.Matches[base.Candidate]{Items: commands.Candidates(query, func(c base.Command) string { return c.Title })})
		},
		Footer: scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
			if palette.List().Shown() == 0 {
				kit.Label{Text: "no such command"}.Draw(frame.View)
			}
		}}),
	})
	palette.Reset()
	root := scenes.Mount(palette)
	show(28, 4, root.Draw)
	root.Handle(input.Key{Rune: 'c'})
	show(28, 4, root.Draw)
	root.Handle(input.Key{Code: input.Enter})
	root.Handle(input.Key{Rune: 'x'})
	show(28, 4, root.Draw)

	// Output:
	// |> command                   |
	// |open             open a file|
	// |close  close this pane an...|
	// |                            |
	// |> c                         |
	// |close  close this pane an...|
	// |                            |
	// |                            |
	// closing
	// |> cx                        |
	// |                            |
	// |                            |
	// |no such command             |
}

// The list behind the table owns the order, whichever way it is asked for one: by a
// press on a title, by automation or, as here, by the application.
func ExampleNewDataTable() {
	scenes := scenetest.New()
	defer scenes.Close()

	type file struct {
		name  string
		lines int
	}
	table := kit.NewDataTable(kit.DataTableConfig[file]{
		Behavior: base.ListConfig[file]{Items: []file{{"main.go", 199}, {"tasks.go", 146}, {"activity.go", 117}}},
		Scope:    kit.Dark(kit.ASCII()).Scope(),
		Columns: []kit.DataColumn[file]{
			{Title: "name", Text: func(f file) string { return f.name }},
			{
				Title: "lines", Align: layout.End, Size: layout.Measured(0, 0),
				Text:    func(f file) string { return strconv.Itoa(f.lines) },
				Compare: func(a, b file) int { return a.lines - b.lines },
			},
		},
	})
	table.Controller().SortBy(1)
	showWidget(scenes, 20, table.HeightForWidth(20), table)

	// Output:
	// |name          lines^|
	// |activity.go      117|
	// |tasks.go         146|
	// |main.go          199|
}

func ExampleEntry() {
	m := kit.Entry{Label: "build", Body: kit.NewParagraph("what changed", grid.Style{})}
	show(20, m.HeightForWidth(20), m.Draw)

	// Output:
	// |build               |
	// |  what changed      |
	// |                    |
}

func ExampleBox() {
	inner := kit.Box{Theme: kit.Theme{Glyphs: kit.Unicode()}, Title: "Plan"}
	show(14, 3, func(v grid.View) {
		kit.Label{Text: "step one"}.Draw(inner.Draw(v))
	})

	// Output:
	// |╭─Plan───────╮|
	// |│step one    │|
	// |╰────────────╯|
}

func ExampleForm() {
	scenes := scenetest.New()
	defer scenes.Close()

	name := base.NewEditor(base.EditorConfig{Placeholder: "who?", SingleLine: true})
	model := base.NewSelect(base.SelectConfig[string]{Items: base.Options("fast", "good")})
	view := kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{Title: "New session", Fields: []*base.Field{
			base.NewField(base.FieldConfig{Label: "Name", Control: name}),
			base.NewField(base.FieldConfig{Label: "Model", Control: model}),
		}},
		Scope: kit.Dark(kit.ASCII()).Scope(),
		Hints: []keymap.Action{base.Submit},
	})
	showWidget(scenes, 22, view.HeightForWidth(22), view)
	// Output:
	// |New session           |
	// |Name                  |
	// |who?                  |
	// |Model                 |
	// |x fast                |
	// |- good                |
	// |enter submit          |
}

func ExampleProgress() {
	// Work with a total gets a bar; work without one gets a Spinner. The cell the bar
	// ends in is drawn as a fraction of itself, so it moves by eighths of a column
	// rather than in jumps of a whole one.
	p := kit.Progress{
		Theme:   kit.Theme{Glyphs: kit.Unicode()},
		Label:   "fetching",
		Done:    3,
		Total:   8,
		Percent: true,
	}
	show(28, p.HeightForWidth(28), p.Draw)

	// Output:
	// |fetching █████▎░░░░░░░░  37%|
}

func ExampleNewTabs_selection() {
	selected := 1
	tabs := kit.NewTabs(kit.TabsConfig{Behavior: base.TabsConfig{Initial: selected, Items: []base.Tab{{Title: "one"}, {Title: "two"}}}, Scope: kit.Theme{Glyphs: kit.ASCII()}.Scope()})
	fmt.Println(tabs.Controller().Selected())
	tabs.Controller().Select(0)
	fmt.Println(tabs.Controller().Selected())
	tabs.Controller().Select(1)
	fmt.Println(tabs.Controller().Selected())

	// Output:
	// 1
	// 0
	// 1
}

func ExampleNewSlider_value() {
	value := 2
	slider := kit.NewSlider(kit.SliderConfig{Behavior: base.SliderConfig{Initial: value, Minimum: 1, Maximum: 8, Label: "workers"}, Scope: kit.Theme{Glyphs: kit.ASCII()}.Scope()})
	slider.Controller().Move(2)
	fmt.Println(slider.Controller().Value())
	slider.Controller().Owner().Set(8)
	fmt.Println(slider.Controller().Value())

	// Output:
	// 4
	// 8
}

func ExampleNewDialog_open() {
	scenes := scenetest.New()
	defer scenes.Close()

	dialog := kit.NewDialog(kit.DialogConfig{Behavior: base.DialogConfig{Title: "Confirm", Content: scenes.Element(kit.Label{Text: "Continue?"})}, Scope: kit.Theme{Glyphs: kit.ASCII()}.Scope()})
	dialog.Controller().Show()
	fmt.Println(dialog.Controller().Open())

	dialog.Controller().Dismiss()
	fmt.Println(dialog.Controller().Open())

	// Output:
	// true
	// false
}

func ExampleDiff() {
	before := strings.Split("keep\nold\nkeep", "\n")
	after := strings.Split("keep\nnew\nkeep", "\n")
	view := kit.NewDiff(kit.DiffConfig{
		Theme: kit.Dark(kit.ASCII()), Hunks: diff.Between(before, after).Hunks(1), Numbers: true,
	})
	show(16, view.HeightForWidth(16), view.Draw)

	// Output:
	// |1 1  keep       |
	// |2   -old        |
	// |  2 +new        |
	// |3 3  keep       |
}
