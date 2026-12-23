package base_test

import (
	"fmt"
	"strings"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func show(w, h int, draw func(grid.View)) {
	for _, row := range gridtest.Paint(w, h, draw) {
		fmt.Printf("|%s|\n", strings.ReplaceAll(row, ".", " "))
	}
}

func showWidget(scenes *scenetest.Scope, w, h int, widget any) { show(w, h, scenes.Mount(widget).Draw) }

func ExampleForm() {
	scenes := scenetest.New()
	defer scenes.Close()

	name := base.NewEditor(base.EditorConfig{SingleLine: true})
	model := base.NewSelect(base.SelectConfig[string]{Items: base.Options("fast", "good")})
	sure := base.NewSelect(base.SelectConfig[bool]{Axis: layout.Across, Items: base.YesNo("yes", "no")})
	form := base.NewForm(base.FormConfig{
		Fields: []*base.Field{
			base.NewField(base.FieldConfig{Label: "Name", Control: name}),
			base.NewField(base.FieldConfig{Label: "Model", Control: model}),
			base.NewField(base.FieldConfig{Label: "Sure?", Control: sure}),
		},
		Look: base.Look{Taken: "x", Free: "-"},
		Submit: func(base.SubmissionID) (scene.ActionState, error) {
			fmt.Println("collected:", name.Text(), model.Value(), sure.Value())
			return scene.Applied, nil
		},
	})
	root := scenes.Mount(form)
	for _, r := range "ada" {
		root.Handle(input.Key{Code: input.Character, Rune: r})
	}
	root.Handle(input.Key{Code: input.Tab})
	root.Handle(input.Key{Code: input.Down})
	root.Handle(input.Key{Code: input.Tab})
	root.Handle(input.Key{Code: input.Left})
	root.Handle(input.Key{Code: input.Enter})
	showWidget(scenes, 16, form.HeightForWidth(16), form)
	// Output:
	// collected: ada good true
	// |Name            |
	// |ada             |
	// |Model           |
	// |- fast          |
	// |x good          |
	// |Sure?           |
	// |x yes  - no     |
}

func ExampleViewport() {
	scenes := scenetest.New()
	defer scenes.Close()

	window := base.NewViewport(base.ViewportConfig{Content: scenes.Element(&tall{rows: 8})})
	showWidget(scenes, 8, 3, window)
	window.Scroll().By(4)
	showWidget(scenes, 8, 3, window)
	// Output:
	// |row 0   |
	// |row 1   |
	// |row 2   |
	// |row 4   |
	// |row 5   |
	// |row 6   |
}
